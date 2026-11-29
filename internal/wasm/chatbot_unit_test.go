package wasm

import (
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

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
