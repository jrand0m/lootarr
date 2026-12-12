// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package unmapped

import (
	"slices"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

var now = time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

func stored(path string, size int64, mod, last time.Time) domain.UnmappedEntry {
	return domain.UnmappedEntry{ID: int64(len(path)), Path: path, Size: size, ModifiedAt: mod, LastSeen: last}
}

func pathsOf[T any](list []T, path func(T) string) []string {
	out := []string{}
	for _, x := range list {
		out = append(out, path(x))
	}
	return out
}

func entryPath(e domain.UnmappedEntry) string { return e.Path }

func TestDiff(t *testing.T) {
	t0 := now.Add(-48 * time.Hour)
	rows := []domain.UnmappedEntry{
		stored("/r/same", 10, t0, now.Add(-time.Hour)),
		stored("/r/old-touch", 10, t0, now.Add(-TouchAfter)),
		stored("/r/resized", 10, t0, now),
		stored("/r/retimed", 10, t0, now),
		stored("/r/gone", 10, t0, now),
		{Path: "/r/ignored", Size: 1, ModifiedAt: t0, LastSeen: now, Ignored: true},
	}
	seen := []Seen{{"/r/same", 10, t0}, {"/r/old-touch", 10, t0}, {"/r/resized", 11, t0}, {"/r/retimed", 10, t0.Add(time.Second)},
		{"/r/new", 5, t0}, {"/r/ignored", 1, t0}}
	c := Diff(rows, seen, true, now)
	if got := pathsOf(c.Add, func(s Seen) string { return s.Path }); !slices.Equal(got, []string{"/r/new"}) {
		t.Errorf("add %v", got)
	}
	if got := pathsOf(c.Update, func(u Update) string { return u.Entry.Path }); !slices.Equal(got, []string{"/r/resized", "/r/retimed"}) {
		t.Errorf("update %v", got)
	}
	if c.Update[0].Seen.Size != 11 {
		t.Errorf("update carries what was seen: %+v", c.Update[0])
	}
	if got := pathsOf(c.Touch, entryPath); !slices.Equal(got, []string{"/r/old-touch"}) {
		t.Errorf("touch %v", got)
	}
	if got := pathsOf(c.Unchanged, entryPath); !slices.Equal(got, []string{"/r/same", "/r/ignored"}) {
		t.Errorf("unchanged %v", got)
	}
	if got := pathsOf(c.Remove, entryPath); !slices.Equal(got, []string{"/r/gone"}) {
		t.Errorf("remove %v", got)
	}
	if !c.Unchanged[1].Ignored {
		t.Error("an ignored entry keeps its flag")
	}
	if c := Diff(rows, nil, false, now); len(c.Add)+len(c.Update)+len(c.Touch)+len(c.Unchanged)+len(c.Remove) != 0 {
		t.Errorf("an unreachable root changes nothing: %+v", c)
	}
	if c := Diff(nil, nil, true, now); len(c.Remove) != 0 || len(c.Add) != 0 {
		t.Errorf("empty: %+v", c)
	}
}

func TestRefreshWritesOnlyChangedSuggestions(t *testing.T) {
	high := []domain.Suggestion{{Label: "Dockside (2026)", Confidence: domain.ConfidenceHigh}}
	rows := []domain.UnmappedEntry{
		{Path: "/r/same", Suggestions: high},
		{Path: "/r/changes"},
		{Path: "/r/ignored", Ignored: true},
		{Path: "/r/still-none"},
	}
	calls := 0
	got := Refresh(rows, func(e domain.UnmappedEntry) []domain.Suggestion {
		calls++
		if e.Path == "/r/still-none" {
			return []domain.Suggestion{}
		}
		return high
	})
	if len(got) != 1 || got[0].Path != "/r/changes" || got[0].Suggestions[0].Label != "Dockside (2026)" || calls != 3 {
		t.Fatalf("%+v (%d calls)", got, calls)
	}
}
