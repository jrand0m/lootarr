// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package wasm

import (
	"context"
	"errors"
	"log/slog"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/tetratelabs/wazero/sys"

	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

func TestModuleErrorsCarryRetryAfterAndAreRedacted(t *testing.T) {
	p := &Pool{m: &Module{Manifest: abi.Manifest{Permissions: abi.Permissions{Secrets: []string{"token", "pin"}}}},
		b: Binding{Settings: map[string]any{"token": "123:SECRET", "pin": "abc"}}}
	err := decodeEnvelope([]byte(`{"error":{"class":"rate_limited","message":"bot123:SECRET slow abc","retryAfterMs":1500}}`), nil, p.redact)
	if plugin.ClassOf(err) != plugin.ClassRateLimited || plugin.RetryAfterOf(err) != 1500*time.Millisecond {
		t.Fatalf("%v %v", err, plugin.RetryAfterOf(err))
	}
	if strings.Contains(err.Error(), "SECRET") || !strings.Contains(err.Error(), "bot[secret] slow abc") {
		t.Fatalf("not redacted (or a short value was): %v", err)
	}
	if plugin.RetryAfterOf(errors.New("x")) != 0 {
		t.Error("plain error has no wait")
	}
}

func TestTransportErrorsDropTheURL(t *testing.T) {
	cause := &url.Error{Op: "Get", URL: "https://api.example.org/bot1:TOKEN/getUpdates", Err: errors.New("connection reset")}
	e := transportError{text: "Get api.example.org: connection reset", err: cause}
	var ue *url.Error
	if !errors.As(e, &ue) || e.Error() != "Get api.example.org: connection reset" {
		t.Fatal(e)
	}
}

func TestFourCharacterSecretsAreMasked(t *testing.T) {
	p := &Pool{m: &Module{Manifest: abi.Manifest{Permissions: abi.Permissions{Secrets: []string{"pin"}}}},
		b: Binding{Settings: map[string]any{"pin": "abcd"}}}
	if got := p.redact("x abcd y"); got != "x [secret] y" {
		t.Fatal(got)
	}
}

func TestRepeatedFailuresRestOnceThenCountAfresh(t *testing.T) {
	now := time.Unix(1000, 0)
	p := &Pool{m: &Module{eng: &Engine{o: Options{Now: func() time.Time { return now }}}, Limits: DefaultLimits()},
		b: Binding{Log: slog.New(slog.DiscardHandler)}}
	trap := errors.New("trap")
	for i := 0; i < degradeAfter; i++ {
		_ = p.fail(context.Background(), "op", trap, time.Second)
	}
	rest := p.coolUntil
	if !rest.Equal(now.Add(degradeCooldown)) {
		t.Fatal(rest)
	}
	now = now.Add(time.Minute)
	for i := 0; i < degradeAfter-1; i++ {
		_ = p.fail(context.Background(), "op", trap, time.Second)
	}
	if !p.coolUntil.Equal(rest) {
		t.Fatal("rested again before three new failures")
	}
}

func TestRunFailuresAreClassifiedByExitCode(t *testing.T) {
	l := DefaultLimits()
	if err := classifyRun(context.Background(), "op", sys.NewExitError(sys.ExitCodeDeadlineExceeded), l, 3*time.Second); plugin.ClassOf(err) != plugin.ClassTimeout ||
		!strings.Contains(err.Error(), "3s time budget") {
		t.Fatal(err)
	}
	if err := classifyRun(context.Background(), "op", sys.NewExitError(7), l, time.Second); plugin.ClassOf(err) != plugin.ClassServerError {
		t.Fatal(err)
	}
}

func TestTheSmallestRetryAfterAndModuleTextOnOneLine(t *testing.T) {
	err := moduleError(&abi.Error{Class: abi.ClassRateLimited, Message: "a\\nb", RetryAfterMs: 1})
	if plugin.RetryAfterOf(err) != time.Millisecond {
		t.Fatal(plugin.RetryAfterOf(err))
	}
	if got := CleanText("a\nb", 10); got != "a b" {
		t.Fatalf("%q", got)
	}
}
