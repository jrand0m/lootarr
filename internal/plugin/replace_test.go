// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package plugin

import (
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

func TestPutReplacesAndRemoveDrops(t *testing.T) {
	r := NewRegistry()
	if err := r.Put(reg("site", KindIndexer, APIVersion)); err != nil {
		t.Fatal(err)
	}
	next := reg("site", KindIndexer, APIVersion)
	next.Manifest.Version = "2"
	if err := r.Put(next); err != nil {
		t.Fatal(err)
	}
	if got, _ := r.Get("site"); got.Manifest.Version != "2" {
		t.Errorf("not replaced: %+v", got.Manifest)
	}
	if r.Put(reg("bad", KindIndexer, APIVersion+1)) == nil || r.Put(Registration{}) == nil {
		t.Error("invalid registration accepted")
	}
	r.Remove("site")
	if _, ok := r.Get("site"); ok {
		t.Error("not removed")
	}
}

func TestNewerThan(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	rels := []domain.Release{{ID: "a", PublishedAt: t0}, {ID: "b", PublishedAt: t0.Add(time.Hour)}}
	fresh, cur := NewerThan(rels, "")
	if len(fresh) != 2 || cur != t0.Add(time.Hour).Format(time.RFC3339Nano)+"|b" {
		t.Fatalf("%v %q", fresh, cur)
	}
	if fresh, again := NewerThan(rels, cur); len(fresh) != 0 || again != cur {
		t.Errorf("replay handed %v, cursor %q", fresh, again)
	}
	if fresh, c := NewerThan(nil, cur); fresh != nil || c != cur {
		t.Error("empty feed moved the cursor")
	}
	later := append(rels, domain.Release{ID: "c", PublishedAt: t0.Add(2 * time.Hour)})
	if fresh, next := NewerThan(later, cur); len(fresh) != 1 || fresh[0].ID != "c" || next != t0.Add(2*time.Hour).Format(time.RFC3339Nano)+"|c" {
		t.Errorf("a newer release after the cursor: %v %q", fresh, next)
	}
	if fresh, next := NewerThan(rels, "unreadable"); len(fresh) != 2 || next != cur {
		t.Errorf("an unreadable cursor keeps everything: %v %q", fresh, next)
	}
}

func TestNewerThanOffersUndatedReleasesWithoutMovingTheCursor(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	rels := []domain.Release{{ID: "undated"}, {ID: "a", PublishedAt: t0}}
	fresh, cur := NewerThan(rels, "")
	if len(fresh) != 2 || cur != t0.Format(time.RFC3339Nano)+"|a" {
		t.Fatalf("first read %v %q", fresh, cur)
	}
	fresh, again := NewerThan(rels, cur)
	if len(fresh) != 1 || fresh[0].ID != "undated" || again != cur {
		t.Errorf("undated release must stay on offer and leave the cursor alone: %v %q", fresh, again)
	}
	if fresh, c := NewerThan([]domain.Release{{ID: "undated"}}, ""); len(fresh) != 1 || c != "" {
		t.Errorf("an undated-only feed sets no cursor: %v %q", fresh, c)
	}
}
