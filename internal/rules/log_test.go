// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rules

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
)

func logged(t *testing.T, buf *bytes.Buffer, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("log lacks %q:\n%s", want, buf.String())
		}
	}
}

func TestRunnerLogsRunsActionsAndUndos(t *testing.T) {
	var buf bytes.Buffer
	w := &world{files: map[string]bool{"a": true}}
	r, _ := newRunner(t, w.rule(ModeLive, 0))
	if r.WithLog(slog.New(slog.NewTextHandler(&buf, nil))) != r {
		t.Fatal("WithLog returns the runner")
	}
	if _, err := r.Run(ctx, "purge"); err != nil {
		t.Fatal(err)
	}
	logged(t, &buf, `msg="rule run" rule=purge mode=live run=1 counts=map[acted:1]`,
		`msg="rule acted" rule=purge action=1 candidate=a ops="[delete a]"`)
	if _, err := r.UndoBy(ctx, 1, "user"); err != nil {
		t.Fatal(err)
	}
	logged(t, &buf, `msg="rule undone" rule=purge action=1 actor=user`)
	w.files["boom"] = true
	_, _ = r.Apply(ctx, "purge", Candidate{Key: "boom"})
	logged(t, &buf, `level=WARN msg="rule action failed" rule=purge action=2 candidate=boom err="disk on fire"`)
}

func TestRunnerWithoutALoggerStaysQuiet(t *testing.T) {
	r, _ := newRunner(t, Rule{ID: "x", Mode: ModeLive, Act: func(context.Context, Candidate) (string, error) { return "", errors.New("no") }})
	r.WithLog(nil)
	if a, err := r.Apply(ctx, "x", Candidate{Key: "k"}); err != nil || a.Status != "failed" {
		t.Fatal(a, err)
	}
}
