// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package domain

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestStorageGate(t *testing.T) {
	var none Storage
	if none.Check(KindMovie, "/movies") != nil {
		t.Fatal("no gate waits for nothing")
	}
	away := StorageAwayError{Folders: []AwayFolder{{"/movies", "is missing"}, {"/tv", "does not answer"}}}
	var kind MediaKind
	var paths []string
	s := Storage(func(k MediaKind, p ...string) error { kind, paths = k, p; return away })
	err := s.Check(KindTV, "/a", "/b")
	if kind != KindTV || len(paths) != 2 || !errors.As(err, &StorageAwayError{}) {
		t.Fatal(kind, paths, err)
	}
	if err.Error() != "waiting for storage: /movies is missing; /tv does not answer" {
		t.Fatal(err)
	}
}

func TestStorageEventsAreKeptAndStreamed(t *testing.T) {
	for _, e := range []EventType{EvStorageAway, EvStorageBack} {
		if !e.Persisted() || !e.Streamed() {
			t.Error(e)
		}
	}
}

func TestStorageEventPaths(t *testing.T) {
	d := StorageEventData{Folders: []AwayFolder{{Path: "/a"}, {Path: "/b"}}}
	if p := d.Paths(); len(p) != 2 || p[0] != "/a" || p[1] != "/b" {
		t.Fatal(p)
	}
}

func TestWhatMayRunWhileStorageIsAway(t *testing.T) {
	away := Storage(func(MediaKind, ...string) error { return StorageAwayError{} })
	there := Storage(func(MediaKind, ...string) error { return nil })
	mode := func(m KindMode) Modes { return func(MediaKind) KindMode { return m } }
	for _, c := range []struct {
		modes         Modes
		storage       Storage
		files, search string // "", "mode" or "storage"
	}{
		{mode(ModeActive), there, "", ""},
		{mode(ModeActive), away, "storage", "storage"},
		{mode(ModeShadow), there, "mode", ""},
		{mode(ModeDisabled), away, "mode", "mode"},
	} {
		if got := reasonOf(MayTouchFiles(KindTV, c.modes, c.storage)); got != c.files {
			t.Errorf("files: %q, want %q", got, c.files)
		}
		if got := reasonOf(MaySearch(KindTV, c.modes, c.storage)); got != c.search {
			t.Errorf("search: %q, want %q", got, c.search)
		}
	}
}

func reasonOf(err error) string {
	var mode ModeError
	switch {
	case errors.As(err, &mode):
		return "mode"
	case errors.Is(err, ErrStorageAway):
		return "storage"
	}
	return ""
}

func TestStorageNowAndReturn(t *testing.T) {
	var now StorageNow
	var back StorageReturn
	if now.Check(context.Background(), KindTV) != nil || !back.Of(KindTV).IsZero() {
		t.Fatal("unset: never away")
	}
	at := time.Unix(5, 0)
	now = func(_ context.Context, k MediaKind, p ...string) error { return errors.New(string(k) + p[0]) }
	back = func(k MediaKind, p ...string) time.Time {
		if k == KindTV && len(p) == 1 {
			return at
		}
		return time.Time{}
	}
	if err := now.Check(context.Background(), KindTV, "/a"); err == nil || err.Error() != "tv/a" {
		t.Fatal(err)
	}
	if !back.Of(KindTV, "/a").Equal(at) {
		t.Fatal("return")
	}
}
