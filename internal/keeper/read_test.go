// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package keeper

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
)

func TestTheArchivePagesWhatTheStoreHolds(t *testing.T) {
	e := newEnv(t)
	a := e.addTorrent("Alpha", plugin.SeedActive, map[string]string{"Alpha/a.mkv": "aaaa"})
	b := e.addTorrent("Beta", plugin.SeedActive, map[string]string{"Beta/b.mkv": "bbbb"})
	e.download(a, domain.StateDownloading, domain.KindMovie)
	e.sync()
	grabbed := true
	recs, next, err := e.svc.Archive(e.ctx, store.TorrentFilter{Grabbed: &grabbed}, "", 10)
	if err != nil || next != "" || len(recs) != 1 || recs[0].InfoHash != a.hash {
		t.Fatalf("grabbed: %v %q %v", recs, next, err)
	}
	recs, next, err = e.svc.Archive(e.ctx, store.TorrentFilter{}, "", 1)
	if err != nil || next == "" || len(recs) != 1 || recs[0].InfoHash != b.hash {
		t.Fatalf("first page: %v %q %v", recs, next, err)
	}
	if _, _, err := e.svc.Archive(e.ctx, store.TorrentFilter{}, "junk", 1); !errors.Is(err, store.ErrBadCursor) {
		t.Fatalf("a bad cursor: %v", err)
	}
}

func TestATorrentAndItsMetadata(t *testing.T) {
	e := newEnv(t)
	tr := e.addTorrent("Alpha", plugin.SeedActive, map[string]string{"Alpha/a.mkv": "aaaa"})
	if _, err := e.svc.Torrent(e.ctx, 1); err != ErrNotFound {
		t.Fatalf("no record yet: %v", err)
	}
	if _, err := e.svc.Metadata(e.ctx, 1); err != ErrNotFound {
		t.Fatalf("no metadata yet: %v", err)
	}
	e.sync()
	rec := e.record(tr)
	got, err := e.svc.Torrent(e.ctx, rec.ID)
	if err != nil || got.InfoHash != tr.hash || got.Magnet == "" {
		t.Fatalf("%+v %v", got, err)
	}
	b, err := e.svc.Metadata(e.ctx, rec.ID)
	if err != nil || string(b) != string(e.client.exports[tr.hash]) {
		t.Fatalf("%q %v", b, err)
	}
}

func TestForgetWaitsUntilTheTorrentLeftAndNoRemovalIsPending(t *testing.T) {
	e := newEnv(t)
	tr := e.addTorrent("Alpha", plugin.SeedActive, map[string]string{"Alpha/a.mkv": "aaaa"})
	e.sync()
	rec := e.record(tr)
	if err := e.svc.Forget(e.ctx, rec.ID); err != ErrConflict {
		t.Fatalf("still in the client: %v", err)
	}
	e.client.snaps = nil
	e.now = e.now.Add(time.Hour)
	e.sync()
	must(t, e.st.Torrents().SetPlan(e.ctx, rec.ID, []byte(`{"step":"planned"}`)))
	if err := e.svc.Forget(e.ctx, rec.ID); err != ErrConflict {
		t.Fatalf("a removal is pending: %v", err)
	}
	must(t, e.st.Torrents().SetPlan(e.ctx, rec.ID, nil))
	must(t, e.svc.Forget(e.ctx, rec.ID))
	if !strings.Contains(e.logs.String(), "torrent forgotten") {
		t.Fatal("forgetting a record is logged")
	}
	if _, err := e.svc.Torrent(e.ctx, rec.ID); err != ErrNotFound {
		t.Fatalf("forgotten: %v", err)
	}
	if err := e.svc.Forget(e.ctx, rec.ID); err != ErrNotFound {
		t.Fatalf("forgotten twice: %v", err)
	}
}

func TestByHashAnswersOnlyPublicTorrents(t *testing.T) {
	e := newEnv(t)
	tr := e.addTorrent("Alpha", plugin.SeedActive, map[string]string{"Alpha/a.mkv": "aaaa"})
	e.sync()
	got, err := e.svc.ByHash(e.ctx, tr.hash)
	if err != nil || len(got) != 1 {
		t.Fatalf("public: %v %v", got, err)
	}
	e.client.snaps[0].Private = true
	e.sync()
	got, err = e.svc.ByHash(e.ctx, tr.hash)
	if err != nil || len(got) != 0 {
		t.Fatalf("private: %v %v", got, err)
	}
}

func TestTheReadAPIReportsAStoreError(t *testing.T) {
	e := newEnv(t)
	e.st.Close()
	_, _, err1 := e.svc.Archive(e.ctx, store.TorrentFilter{}, "", 1)
	_, err2 := e.svc.Torrent(e.ctx, 1)
	_, err3 := e.svc.Metadata(e.ctx, 1)
	_, err4 := e.svc.ByHash(e.ctx, "aa")
	err5 := e.svc.Forget(e.ctx, 1)
	for i, err := range []error{err1, err2, err3, err4, err5} {
		if err == nil || errors.Is(err, ErrNotFound) {
			t.Errorf("call %d: %v", i, err)
		}
	}
}
