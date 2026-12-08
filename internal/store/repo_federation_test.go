// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

func TestFederationMigrationAppliesOnExistingDatabase(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "x.db")
	db, err := openDB(path, false, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	all, err := loadMigrations(migrationFS)
	if err != nil {
		t.Fatal(err)
	}
	var before []migration
	for _, m := range all {
		if m.version < 340 {
			before = append(before, m)
		}
	}
	if err := applyMigrations(ctx, db, before, path, filepath.Join(dir, "b"), Progress{}); err != nil {
		t.Fatal(err)
	}
	if err := applyMigrations(ctx, db, all, path, filepath.Join(dir, "b"), Progress{}); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRow("SELECT count(*) FROM fed_changes").Scan(&n); err != nil {
		t.Fatal(err)
	}
}

func fedStore(t *testing.T) (Federation, context.Context) {
	t.Helper()
	return open(t, t.TempDir()).Federation(), context.Background()
}

func TestFederationNodeIsKeptAcrossSaves(t *testing.T) {
	f, ctx := fedStore(t)
	if _, ok, err := f.Node(ctx); ok || err != nil {
		t.Fatalf("empty: %v %v", ok, err)
	}
	at := time.UnixMilli(1000)
	n := FedNode{NodeID: "a", Incarnation: "k1", Mode: "observed-remove", HLC: "h1", JoinStamp: "j1", EnabledAt: at}
	if err := f.SaveNode(ctx, n); err != nil {
		t.Fatal(err)
	}
	n2 := FedNode{NodeID: "zzz", Incarnation: "k9", Mode: "grow-only", HLC: "h2", JoinStamp: "other", EnabledAt: at.Add(time.Hour)}
	if err := f.SaveNode(ctx, n2); err != nil {
		t.Fatal(err)
	}
	got, ok, err := f.Node(ctx)
	want := FedNode{NodeID: "a", Incarnation: "k1", Mode: "grow-only", HLC: "h2", JoinStamp: "j1", EnabledAt: at}
	if !ok || err != nil || got.NodeID != want.NodeID || got.Incarnation != want.Incarnation || got.Mode != want.Mode ||
		got.HLC != want.HLC || got.JoinStamp != want.JoinStamp || !got.EnabledAt.Equal(want.EnabledAt) {
		t.Fatalf("%+v %v %v", got, ok, err)
	}
	if err := f.SaveNode(ctx, FedNode{NodeID: "a", Mode: "bogus"}); err == nil {
		t.Fatal("unknown mode must be rejected")
	}
}

func TestFederationItemsUpsertGetAndList(t *testing.T) {
	f, ctx := fedStore(t)
	for _, it := range []FedItem{
		{Key: "movie:tmdb:2", Kind: "movie", Present: true, Intent: "i1", Doc: `{"a":1}`},
		{Key: "movie:tmdb:1", Kind: "movie", Present: false, Intent: "i2", Doc: `{}`},
		{Key: "tv:tmdb:9", Kind: "tv", Present: true, Intent: "i3", Doc: `{}`},
	} {
		if err := f.PutItem(ctx, it); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.PutItem(ctx, FedItem{Key: "movie:tmdb:2", Kind: "movie", Present: false, Intent: "i9", Doc: `{"a":2}`}); err != nil {
		t.Fatal(err)
	}
	got, ok, err := f.Item(ctx, "movie:tmdb:2")
	if !ok || err != nil || got.Present || got.Intent != "i9" || got.Doc != `{"a":2}` {
		t.Fatalf("%+v %v %v", got, ok, err)
	}
	if _, ok, _ := f.Item(ctx, "nope"); ok {
		t.Fatal("missing item found")
	}
	page, err := f.Items(ctx, "movie", "", 1)
	if err != nil || len(page) != 1 || page[0].Key != "movie:tmdb:1" {
		t.Fatalf("%+v %v", page, err)
	}
	page, _ = f.Items(ctx, "movie", "movie:tmdb:1", 10)
	if len(page) != 1 || page[0].Key != "movie:tmdb:2" {
		t.Fatalf("after: %+v", page)
	}
	all, _ := f.Items(ctx, "", "", 10)
	if len(all) != 3 {
		t.Fatalf("all kinds: %+v", all)
	}
}

func chg(origin, kind string, counter uint64) FedChange {
	return FedChange{Origin: origin, Kind: kind, Counter: counter, Stamp: "s", ItemKey: kind + ":x:1",
		Delta: `{}`, ReceivedAt: time.UnixMilli(5)}
}

func TestFederationAppendChangeIsIdempotent(t *testing.T) {
	f, ctx := fedStore(t)
	added, err := f.AppendChange(ctx, chg("a", "movie", 1))
	if !added || err != nil {
		t.Fatalf("%v %v", added, err)
	}
	dup := chg("a", "movie", 1)
	dup.Delta = `{"changed":true}`
	added, err = f.AppendChange(ctx, dup)
	if added || err != nil {
		t.Fatalf("duplicate must be ignored: %v %v", added, err)
	}
	got, _ := f.ChangesAfter(ctx, nil, nil, 10)
	if len(got) != 1 || got[0].Delta != `{}` {
		t.Fatalf("%+v", got)
	}
}

func TestFederationChangesAfterVectorKindsAndLimit(t *testing.T) {
	f, ctx := fedStore(t)
	for _, c := range []FedChange{
		chg("a", "movie", 1), chg("a", "movie", 2), chg("a", "movie", 3),
		chg("b", "movie", 1), chg("a", "tv", 1), chg("b", "tv", 2),
	} {
		if _, err := f.AppendChange(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	vec := FedVector{{"a", "movie"}: 1, {"b", "movie"}: 1}
	got, err := f.ChangesAfter(ctx, vec, []domain.MediaKind{domain.KindMovie}, 10)
	if err != nil || len(got) != 2 || got[0].Counter != 2 || got[1].Counter != 3 {
		t.Fatalf("%+v %v", got, err)
	}
	got, _ = f.ChangesAfter(ctx, vec, nil, 10)
	if len(got) != 4 {
		t.Fatalf("all kinds: %+v", got)
	}
	got, _ = f.ChangesAfter(ctx, vec, nil, 3)
	if len(got) != 3 {
		t.Fatalf("limit: %+v", got)
	}
	got, _ = f.ChangesAfter(ctx, nil, []domain.MediaKind{domain.KindTV}, 10)
	if len(got) != 2 {
		t.Fatalf("empty vector sends everything of the kind: %+v", got)
	}
}

func TestFederationVectorsPerPeer(t *testing.T) {
	f, ctx := fedStore(t)
	if err := f.SetVector(ctx, "", FedVector{{"a", "movie"}: 4}); err != nil {
		t.Fatal(err)
	}
	if err := f.SetVector(ctx, "p", FedVector{{"a", "movie"}: 2, {"b", "tv"}: 7}); err != nil {
		t.Fatal(err)
	}
	if err := f.SetVector(ctx, "p", FedVector{{"a", "movie"}: 3}); err != nil {
		t.Fatal(err)
	}
	own, _ := f.Vector(ctx, "")
	peer, err := f.Vector(ctx, "p")
	if err != nil || len(own) != 1 || own[FedStream{"a", "movie"}] != 4 || len(peer) != 2 ||
		peer[FedStream{"a", "movie"}] != 3 || peer[FedStream{"b", "tv"}] != 7 {
		t.Fatalf("%v %v %v", own, peer, err)
	}
}

func TestFederationFloorOnlyRisesAndPruneDropsAtOrBelow(t *testing.T) {
	f, ctx := fedStore(t)
	for n := uint64(1); n <= 4; n++ {
		if _, err := f.AppendChange(ctx, chg("a", "movie", n)); err != nil {
			t.Fatal(err)
		}
	}
	_, _ = f.AppendChange(ctx, chg("b", "movie", 1))
	for _, c := range []uint64{3, 2} {
		if err := f.SetFloor(ctx, FedStream{"a", "movie"}, c); err != nil {
			t.Fatal(err)
		}
	}
	fl, err := f.Floor(ctx)
	if err != nil || fl[FedStream{"a", "movie"}] != 3 {
		t.Fatalf("%v %v", fl, err)
	}
	n, err := f.Prune(ctx)
	if err != nil || n != 3 {
		t.Fatalf("pruned %d %v", n, err)
	}
	left, _ := f.ChangesAfter(ctx, nil, nil, 10)
	if len(left) != 2 {
		t.Fatalf("%+v", left)
	}
}

func TestFederationMergeTxCommitsLogItemAndVectorTogether(t *testing.T) {
	f, ctx := fedStore(t)
	err := f.MergeTx(ctx, func(tx FedTx) error {
		if _, err := tx.AppendChange(ctx, chg("a", "movie", 1)); err != nil {
			return err
		}
		if err := tx.PutItem(ctx, FedItem{Key: "movie:x:1", Kind: "movie", Doc: `{}`}); err != nil {
			return err
		}
		if _, ok, err := tx.Item(ctx, "movie:x:1"); !ok || err != nil {
			t.Errorf("tx must see its own write: %v %v", ok, err)
		}
		return tx.SetVector(ctx, "", FedVector{{"a", "movie"}: 1})
	})
	if err != nil {
		t.Fatal(err)
	}
	assertMerged(t, f, ctx, 1)
}

func TestFederationMergeTxRollsBackOnError(t *testing.T) {
	f, ctx := fedStore(t)
	boom := errors.New("boom")
	err := f.MergeTx(ctx, func(tx FedTx) error {
		_, _ = tx.AppendChange(ctx, chg("a", "movie", 1))
		_ = tx.PutItem(ctx, FedItem{Key: "movie:x:1", Kind: "movie", Doc: `{}`})
		_ = tx.SetVector(ctx, "", FedVector{{"a", "movie"}: 1})
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("%v", err)
	}
	assertMerged(t, f, ctx, 0)
}

func assertMerged(t *testing.T, f Federation, ctx context.Context, want int) {
	t.Helper()
	ch, _ := f.ChangesAfter(ctx, nil, nil, 10)
	items, _ := f.Items(ctx, "", "", 10)
	vec, _ := f.Vector(ctx, "")
	if len(ch) != want || len(items) != want || len(vec) != want {
		t.Fatalf("changes %d items %d vector %d, want %d each", len(ch), len(items), len(vec), want)
	}
}

func TestFederationPeersUpsertAndList(t *testing.T) {
	f, ctx := fedStore(t)
	p := FedPeer{NodeID: "b", FirstHello: "h", Kinds: `["movie"]`}
	if err := f.PutPeer(ctx, p); err != nil {
		t.Fatal(err)
	}
	sync := time.UnixMilli(77)
	p.LastSyncAt = &sync
	p.Paused = "version"
	p.Forgotten = true
	if err := f.PutPeer(ctx, p); err != nil {
		t.Fatal(err)
	}
	got, err := f.Peers(ctx)
	if err != nil || len(got) != 1 || got[0].Paused != "version" || !got[0].Forgotten ||
		got[0].LastSyncAt == nil || !got[0].LastSyncAt.Equal(sync) {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestFederationTxHasChangeSeesLoggedCounters(t *testing.T) {
	f, ctx := fedStore(t)
	err := f.MergeTx(ctx, func(tx FedTx) error {
		if _, err := tx.AppendChange(ctx, chg("a", "movie", 2)); err != nil {
			return err
		}
		for _, c := range []struct {
			origin, kind string
			n            uint64
			want         bool
		}{{"a", "movie", 2, true}, {"a", "movie", 1, false}, {"a", "tv", 2, false}, {"b", "movie", 2, false}} {
			if got, err := tx.HasChange(ctx, c.origin, c.kind, c.n); err != nil || got != c.want {
				t.Errorf("%s/%s/%d: %v %v", c.origin, c.kind, c.n, got, err)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
