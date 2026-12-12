// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package keeper

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

// gone lists a torrent, archives it and lets the client drop it.
func (e *env) gone(tr torrent) {
	e.t.Helper()
	e.manual()
	e.sync()
	e.client.snaps = nil
	e.now = e.now.Add(time.Hour)
	e.sync()
}

func TestARedownloadSendsTheStoredMetadataThroughTheQueue(t *testing.T) {
	e := newEnv(t)
	tr := e.addTorrent("M", plugin.SeedActive, map[string]string{"M/m.mkv": content(3000)})
	d := e.download(tr, domain.StateImported, domain.KindMovie)
	e.gone(tr)
	r, err := e.svc.Redownload(e.ctx, e.record(tr).ID)
	if err != nil || len(e.q.grabs) != 1 {
		t.Fatalf("%+v %v", r, err)
	}
	req := e.q.grabs[0]
	if req.Payload == nil || !reflect.DeepEqual(*req.Payload, plugin.Payload{Kind: "torrent", Content: e.client.exports[tr.hash],
		Name: "M"}) {
		t.Fatalf("payload: %+v", req.Payload)
	}
	if req.Kind != domain.KindMovie || len(req.Items) != 1 || req.Items[0].Ref != movie7 || req.Release.InfoHash != tr.hash ||
		req.Origin != domain.OriginInteractive || req.Downloader != "qb" {
		t.Fatalf("request: %+v", req)
	}
	nd, ok, err := e.st.Queue().Download(e.ctx, r.DownloadID)
	if err != nil || !ok || nd.GrabID != r.GrabID || r.GrabID == 0 || nd.ID == d.ID {
		t.Fatalf("readd %+v: %+v %v %v", r, nd, ok, err)
	}
	if !strings.Contains(e.logs.String(), "torrent re-added") {
		t.Fatalf("log:\n%s", e.logs.String())
	}
}

func TestARedownloadWithoutMetadataSendsTheMagnet(t *testing.T) {
	e := newEnv(t)
	tr := e.addTorrent("M", plugin.SeedActive, map[string]string{"M/m.mkv": content(3000)})
	e.download(tr, domain.StateImported, domain.KindMovie)
	delete(e.client.exports, tr.hash)
	e.gone(tr)
	rec := e.record(tr)
	if _, err := e.svc.Redownload(e.ctx, rec.ID); err != nil {
		t.Fatal(err)
	}
	if p := e.q.grabs[0].Payload; p == nil || !reflect.DeepEqual(*p, plugin.Payload{Kind: "magnet", URL: rec.Magnet, Name: "M"}) {
		t.Fatalf("payload: %+v", p)
	}
}

func TestATorrentLootarrDidNotGrabIsAddedToItsCategory(t *testing.T) {
	e := newEnv(t)
	tr := e.addTorrent("Hand", plugin.SeedActive, map[string]string{"Hand/m.mkv": content(3000)})
	e.client.snaps[0].Category = "manual"
	e.gone(tr)
	r, err := e.svc.Redownload(e.ctx, e.record(tr).ID)
	if err != nil || r != (Readd{}) || len(e.q.grabs) != 0 || len(e.client.added) != 1 {
		t.Fatalf("%+v %v grabs %v added %v", r, err, e.q.grabs, e.client.added)
	}
	if a := e.client.added[0]; a.Category != "manual" || a.Payload.Kind != "torrent" || a.Payload.Name != "Hand" {
		t.Fatalf("added: %+v", a)
	}
	e.client.addErr = errBoom
	if _, err := e.svc.Redownload(e.ctx, e.record(tr).ID); !errors.Is(err, errBoom) {
		t.Fatalf("a refused add: %v", err)
	}
}

func TestARedownloadWhoseDownloadIsGoneIsAddedToItsCategory(t *testing.T) {
	e := newEnv(t)
	tr := e.addTorrent("M", plugin.SeedActive, map[string]string{"M/m.mkv": content(3000)})
	e.gone(tr)
	must(t, e.st.Torrents().Link(e.ctx, e.record(tr).ID, 999))
	if _, err := e.svc.Redownload(e.ctx, e.record(tr).ID); err != nil || len(e.client.added) != 1 || len(e.q.grabs) != 0 {
		t.Fatalf("%v %v", err, e.q.grabs)
	}
}

func TestARedownloadIsRefused(t *testing.T) {
	e := newEnv(t)
	held := e.addTorrent("Held", plugin.SeedActive, map[string]string{"Held/m.mkv": content(3000)})
	e.manual()
	e.sync()
	if _, err := e.svc.Redownload(e.ctx, e.record(held).ID); err != ErrConflict {
		t.Fatalf("the client holds it: %v", err)
	}
	if _, err := e.svc.Redownload(e.ctx, 999); err != ErrNotFound {
		t.Fatalf("unknown: %v", err)
	}
	e.client.listErr = errBoom
	if _, err := e.svc.Redownload(e.ctx, e.record(held).ID); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("unreachable: %v", err)
	}
	e.plain = true
	if _, err := e.svc.Redownload(e.ctx, e.record(held).ID); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("a client without the capability: %v", err)
	}
	e.plain = false
	e.client.listErr = nil
	bare := e.addTorrent("Bare", plugin.SeedActive, map[string]string{"Bare/m.mkv": content(3001)})
	e.client.snaps[len(e.client.snaps)-1].Magnet = ""
	delete(e.client.exports, bare.hash)
	e.cfg.ExportsPerRun = 0
	e.sync()
	if _, err := e.svc.Redownload(e.ctx, e.record(bare).ID); err != ErrNoMagnet {
		t.Fatalf("no magnet: %v", err)
	}
}

func TestARedownloadReportsTheGrabsError(t *testing.T) {
	e := newEnv(t)
	tr := e.addTorrent("M", plugin.SeedActive, map[string]string{"M/m.mkv": content(3000)})
	e.download(tr, domain.StateImported, domain.KindMovie)
	e.gone(tr)
	e.q.grabErr = errBoom
	if _, err := e.svc.Redownload(e.ctx, e.record(tr).ID); !errors.Is(err, errBoom) {
		t.Fatalf("grab: %v", err)
	}
}
