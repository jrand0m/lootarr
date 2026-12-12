// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package queue

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

// untrackedEnv has lootarr's client "qb" and a second client "other".
func untrackedEnv(t *testing.T) (*env, *fakeDL) {
	e := newEnv(t)
	other := newDL()
	e.svc.d.Plugins = &plugins{ix: e.ix, dls: []Downloader{{Key: "qb", Impl: e.dl}, {Key: "other", Impl: other}}}
	return e, other
}

func TestRemoveUntrackedAsksTheClientAndPublishesNothing(t *testing.T) {
	e, _ := untrackedEnv(t)
	before := len(e.rec.All())
	if err := e.svc.RemoveUntracked(ctx, "qb", "ccc", true); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.RemoveUntracked(ctx, "qb", "ddd", false); err != nil {
		t.Fatal(err)
	}
	if del, ok := e.dl.removed["ccc"]; !ok || !del {
		t.Fatalf("with files: %v %v", del, ok)
	}
	if del, ok := e.dl.removed["ddd"]; !ok || del {
		t.Fatalf("without files: %v %v", del, ok)
	}
	if len(e.rec.All()) != before {
		t.Fatalf("events published: %+v", e.rec.All()[before:])
	}
}

func TestRemoveUntrackedRefusesALiveDownload(t *testing.T) {
	e, other := untrackedEnv(t)
	d := e.grab(t, "aaa")
	if err := e.svc.RemoveUntracked(ctx, "qb", "AAA", true); !errors.Is(err, ErrTracked) {
		t.Fatalf("live download removed: %v", err)
	}
	if len(e.dl.removed) != 0 {
		t.Fatal("client asked")
	}
	// the same hash in another client is not lootarr's
	if err := e.svc.RemoveUntracked(ctx, "other", "aaa", false); err != nil || len(other.removed) != 1 {
		t.Fatalf("other client: %v %v", err, other.removed)
	}
	// a download lootarr removed no longer holds the hash
	if err := e.svc.Remove(ctx, d.ID, RemoveOptions{}); err != nil {
		t.Fatal(err)
	}
	delete(e.dl.removed, "aaa")
	if err := e.svc.RemoveUntracked(ctx, "qb", "aaa", true); err != nil || !e.dl.removed["aaa"] {
		t.Fatalf("removed download blocks: %v", err)
	}
}

func TestRemoveUntrackedEveryStateButRemovedBlocks(t *testing.T) {
	e, _ := untrackedEnv(t)
	imported(t, e, "aaa")
	if err := e.svc.RemoveUntracked(ctx, "qb", "aaa", false); !errors.Is(err, ErrTracked) {
		t.Fatalf("imported download removed: %v", err)
	}
	b := e.grab(t, "bbb")
	failImport(t, e, b.ID)
	if err := e.svc.RemoveUntracked(ctx, "qb", "bbb", false); !errors.Is(err, ErrTracked) {
		t.Fatalf("failed download removed: %v", err)
	}
}

func TestRemoveUntrackedErrors(t *testing.T) {
	e, _ := untrackedEnv(t)
	if err := e.svc.RemoveUntracked(ctx, "nope", "ccc", false); !errors.Is(err, ErrUnknownClient) {
		t.Fatalf("unknown client: %v", err)
	}
	// a torrent the client no longer has is already gone
	e.dl.opErr = fmt.Errorf("torrent ccc: %w", plugin.ErrNotFound)
	if err := e.svc.RemoveUntracked(ctx, "qb", "ccc", true); err != nil {
		t.Fatalf("repeat: %v", err)
	}
	e.dl.opErr = errors.New("client down")
	if err := e.svc.RemoveUntracked(ctx, "qb", "ccc", true); err == nil {
		t.Fatal("client error swallowed")
	}
}

func TestRemoveUntrackedIsRecordedWhileAKindIsInShadow(t *testing.T) {
	e, _ := untrackedEnv(t)
	e.svc.d.Modes = func(k domain.MediaKind) domain.KindMode {
		if k == domain.KindBook {
			return domain.ModeShadow
		}
		return domain.ModeActive
	}
	if err := e.svc.RemoveUntracked(ctx, "qb", "ccc", true); !errors.Is(err, ErrShadowed) {
		t.Fatalf("shadow: %v", err)
	}
	sh := e.rec.Of(domain.EvClientShadowed)
	if len(e.dl.removed) != 0 || len(sh) != 1 {
		t.Fatalf("client %v, shadowed %d", e.dl.removed, len(sh))
	}
	data := sh[0].Data.(domain.ClientActionData)
	if data.Downloader != "qb" || data.Action != "remove-untracked" || data.Args["id"] != "ccc" || data.Args["deleteFiles"] != true {
		t.Fatalf("%+v", data)
	}
	// a disabled kind does not stop it: the torrent belongs to no kind
	e.svc.d.Modes = func(domain.MediaKind) domain.KindMode { return domain.ModeDisabled }
	if err := e.svc.RemoveUntracked(ctx, "qb", "ccc", true); err != nil || !e.dl.removed["ccc"] {
		t.Fatalf("disabled: %v", err)
	}
}
