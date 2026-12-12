// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package freesearch

import (
	"bytes"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

func TestResultsKeepTheLastSearchesForAWhile(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	var logs bytes.Buffer
	r := NewResults(func() time.Time { return now }, slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	first := r.Start()
	if !r.Put(first, domain.Release{ID: "a", Title: "first"}) || !r.Put(first, domain.Release{ID: "a", Title: "again"}) {
		t.Fatal("put")
	}
	second := r.Start()
	r.Put(second, domain.Release{ID: "b"})
	if rel, ok := r.Get("a"); !ok || rel.Title != "first" {
		t.Fatalf("the first copy of a release is kept: %+v %v", rel, ok)
	}
	if _, ok := r.Get("b"); !ok {
		t.Fatal("either kept search answers")
	}
	r.Start()
	if _, ok := r.Get("a"); ok {
		t.Fatal("a third search drops the oldest")
	}
	if _, ok := r.Get("b"); !ok {
		t.Fatal("the newer search stays")
	}
	now = now.Add(KeepFor)
	if _, ok := r.Get("b"); !ok {
		t.Fatal("kept for exactly KeepFor")
	}
	now = now.Add(time.Second)
	if _, ok := r.Get("b"); ok {
		t.Fatal("an expired search is dropped")
	}
	if l := logs.String(); !strings.Contains(l, `dropped" searches=1 releases=1`) || !strings.Contains(l, `dropped" searches=2 releases=1`) {
		t.Fatalf("each drop is logged with what it dropped: %s", logs.String())
	}
}

func TestResultsLogOnlyWhatTheyDrop(t *testing.T) {
	var logs bytes.Buffer
	r := NewResults(time.Now, bufLog(&logs, slog.LevelDebug))
	r.Put(r.Start(), domain.Release{ID: "a"})
	r.Start()
	if _, ok := r.Get("a"); !ok || logs.Len() != 0 {
		t.Fatalf("nothing is dropped while searches fit: %v %s", ok, logs.String())
	}
}

func TestResultsHoldAtMostOneSearchCap(t *testing.T) {
	r := NewResults(time.Now, slog.Default())
	b := r.Start()
	for i := range PerSearch {
		if !r.Put(b, domain.Release{ID: fmt.Sprint(i)}) {
			t.Fatalf("refused release %d", i)
		}
	}
	if r.Put(b, domain.Release{ID: "one more"}) {
		t.Fatal("a full search takes no more")
	}
	if !r.Put(b, domain.Release{ID: "7"}) {
		t.Fatal("a release already kept is no new entry")
	}
}

func TestResultsAreSafeForConcurrentUse(t *testing.T) {
	r := NewResults(time.Now, slog.Default())
	var wg sync.WaitGroup
	for w := range 4 {
		wg.Go(func() {
			b := r.Start()
			for i := range 100 {
				r.Put(b, domain.Release{ID: fmt.Sprint(w, i)})
				r.Get(fmt.Sprint(w, i))
			}
		})
	}
	wg.Wait()
}
