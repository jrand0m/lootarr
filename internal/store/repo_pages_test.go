// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"slices"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

func TestActionPagesFromTheFirstID(t *testing.T) {
	st := open(t, t.TempDir())
	first := action(t, st, "upgradereplace", "acted", "/m/a.mkv", `{}`, nil, t0)
	second := action(t, st, "upgradereplace", "acted", "/m/b.mkv", `{}`, nil, t0.Add(time.Hour))
	r := st.Rules()
	if list, next, err := r.Actions(ctx, 0, 1); err != nil || !slices.Equal(ids(list), []int64{second}) || next != second {
		t.Fatalf("a full page of one: %v %d %v", ids(list), next, err)
	}
	if list, _, _ := r.Actions(ctx, first, 10); len(list) != 0 {
		t.Fatalf("before the first: %v", ids(list))
	}
	if list, next, _ := r.Actions(ctx, 0, 0); len(list) != 0 || next != 0 {
		t.Fatalf("an empty page: %v %d", ids(list), next)
	}
	if list, _, _ := r.Recycled(ctx, RecycleQuery{Cursor: first, Limit: 10}); len(list) != 0 {
		t.Fatalf("recycled before the first: %v", ids(list))
	}
}

func TestUnmappedPagesAndBatches(t *testing.T) {
	st := open(t, t.TempDir())
	r, ctx := st.Unmapped(), t.Context()
	stored, err := r.UpsertAll(ctx, []domain.UnmappedEntry{entry("/m", "a.mkv", domain.ConfidenceNone), entry("/m", "b.mkv", domain.ConfidenceNone)})
	if err != nil {
		t.Fatal(err)
	}
	if list, err := r.ByRoot(ctx, "/m"); err != nil || len(list) != 2 {
		t.Fatalf("by root: %v %v", paths(list), err)
	}
	if list, next, _ := r.Page(ctx, UnmappedQuery{Limit: 1}); len(list) != 1 || next != list[0].ID {
		t.Fatalf("a full page of one: %v %d", paths(list), next)
	}
	if list, _, _ := r.Page(ctx, UnmappedQuery{Cursor: stored[0].ID, Limit: 10}); !slices.Equal(paths(list), []string{stored[1].Path}) {
		t.Fatalf("after the first: %v", paths(list))
	}
	for i := range stored {
		stored[i].Size = 300
	}
	if err := r.Seen(ctx, stored); err != nil {
		t.Fatal(err)
	}
	for _, e := range stored {
		if got, _, _ := r.Get(ctx, e.ID); got.Size != 300 {
			t.Errorf("seen: %+v", got)
		}
	}
	if FolderOf("/m", "/m/a.mkv") != "" || FolderOf("/m", "/m/A/a.mkv") != "A" || FolderOf("m", "/m/a.mkv") != "" {
		t.Error("folder of")
	}
}
