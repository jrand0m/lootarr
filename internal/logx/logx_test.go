// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package logx

import (
	"bytes"
	"errors"
	"log/slog"
	"testing"
)

func TestWarnIfLogsAFailureWithItsError(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{ReplaceAttr: noTime}))
	WarnIf(log, "read a file", errors.New("gone"), "path", "/a")
	if got, want := buf.String(), "level=WARN msg=\"read a file\" path=/a err=gone\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestWarnIfIsQuietWithoutAnError(t *testing.T) {
	var buf bytes.Buffer
	WarnIf(slog.New(slog.NewTextHandler(&buf, nil)), "read a file", nil, "path", "/a")
	if buf.Len() != 0 {
		t.Fatalf("logged %q", buf.String())
	}
}

func noTime(_ []string, a slog.Attr) slog.Attr {
	if a.Key == slog.TimeKey {
		return slog.Attr{}
	}
	return a
}
