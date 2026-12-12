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
)

var movie7 = domain.ItemRef{Kind: domain.KindMovie, ID: 7}

// imported lists a movie lootarr grabbed and imported into the library,
// then lets the client drop it; it answers the torrent and the library file.
func (e *env) imported(state domain.DownloadState) (torrent, domain.LibraryFile) {
	e.t.Helper()
	tr := e.addTorrent("M", plugin.SeedActive, map[string]string{"M/m.mkv": content(3000)})
	d := e.download(tr, state, domain.KindMovie)
	f := e.libraryFile("Movies/m.mkv", content(3000), d.ID, "M/m.mkv")
	e.manual()
	e.sync()
	e.client.snaps = nil
	e.now = e.now.Add(time.Hour)
	e.sync()
	return tr, f
}

// missing reports a library file gone from disk, as the file check does.
func (e *env) missing(path string, reason string, items ...domain.ItemRef) {
	evItems := make([]domain.EventItem, len(items))
	for i, it := range items {
		evItems[i] = domain.EventItem{Ref: it}
	}
	e.svc.OnEvent(e.ctx, domain.Event{Type: domain.EvFileDeleted, Actor: "system", Items: evItems,
		Data: domain.FileEventData{Path: path, Reason: reason}})
}

func (e *env) offers(state string) []OfferView {
	e.t.Helper()
	out, err := e.svc.Offers(e.ctx, state)
	must(e.t, err)
	return out
}

func TestAMissingLibraryFileOffersItsTorrentOnce(t *testing.T) {
	e := newEnv(t)
	tr, f := e.imported(domain.StateRemoved) // lootarr removed the torrent after the import
	e.missing(f.Path, "missing", movie7)
	e.missing(f.Path, "missing", movie7)
	got := e.offers("open")
	rec := e.record(tr)
	want := OfferView{ID: got[0].ID, TorrentID: rec.ID, Name: "M", Item: movie7, Path: f.Path, State: OfferOpen,
		OfferedAt: e.now}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("offers: %+v", got)
	}
	evs := e.rec.Of(domain.EvRedownloadOffered)
	if len(evs) != 1 || evs[0].Data != (domain.RedownloadOfferData{Offer: want.ID, TorrentID: rec.ID, Name: "M", Item: movie7,
		Path: f.Path}) || evs[0].Items[0].Ref != movie7 || evs[0].Kind != domain.KindMovie {
		t.Fatalf("history: %+v", evs)
	}
	if !strings.Contains(e.logs.String(), "re-download offered") {
		t.Fatalf("log:\n%s", e.logs.String())
	}
	if all := e.offers("all"); len(all) != 1 {
		t.Fatalf("all: %+v", all)
	}
}

func TestNoOfferWithoutAReason(t *testing.T) {
	cases := map[string]func(e *env, tr torrent, f domain.LibraryFile){
		"recycled by an upgrade": func(e *env, _ torrent, f domain.LibraryFile) { e.missing(f.Path, "recycled", movie7) },
		"another file":           func(e *env, _ torrent, _ domain.LibraryFile) { e.missing("/elsewhere.mkv", "missing", movie7) },
		"not file data": func(e *env, _ torrent, _ domain.LibraryFile) {
			e.svc.OnEvent(e.ctx, domain.Event{Type: domain.EvFileDeleted, Data: "x"})
		},
		"no magnet": func(e *env, tr torrent, f domain.LibraryFile) {
			e.client.snaps = []plugin.Snapshot{{DownloadID: tr.hash, Name: "M"}}
			e.sync()
			e.missing(f.Path, "missing", movie7)
		},
		"a live download of the item": func(e *env, _ torrent, f domain.LibraryFile) {
			other := torrent{name: "Other", hash: hashOf("Other")}
			e.downloadAt(other, domain.StateDownloading, domain.KindMovie, e.now)
			e.missing(f.Path, "missing", movie7)
		},
	}
	for name, run := range cases {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			tr, f := e.imported(domain.StateImported)
			run(e, tr, f)
			if got := e.offers(""); len(got) != 0 {
				t.Fatalf("offers: %+v", got)
			}
		})
	}
}

func TestAnsweringAnOffer(t *testing.T) {
	e := newEnv(t)
	_, f := e.imported(domain.StateImported)
	e.missing(f.Path, "missing", movie7, domain.ItemRef{Kind: domain.KindMovie, ID: 8})
	open := e.offers("open")
	if len(open) != 2 {
		t.Fatalf("one offer per item: %+v", open)
	}
	e.now = e.now.Add(time.Minute)
	v, readd, err := e.svc.AnswerOffer(e.ctx, open[0].ID, false)
	if err != nil || readd != nil || v.State != OfferDismissed || v.ID != open[0].ID {
		t.Fatalf("dismissed: %+v %v %v", v, readd, err)
	}
	if _, _, err := e.svc.AnswerOffer(e.ctx, open[0].ID, true); !errors.Is(err, ErrOfferClosed) {
		t.Fatalf("closed: %v", err)
	}
	v, readd, err = e.svc.AnswerOffer(e.ctx, open[1].ID, true)
	if err != nil || readd == nil || readd.GrabID == 0 || v.State != OfferAccepted || len(e.q.grabs) != 1 {
		t.Fatalf("accepted: %+v %+v %v", v, readd, err)
	}
	if got := e.offers("open"); len(got) != 0 {
		t.Fatalf("open: %+v", got)
	}
	if _, _, err := e.svc.AnswerOffer(e.ctx, 999, true); err != ErrNotFound {
		t.Fatalf("unknown: %v", err)
	}
	if !strings.Contains(e.logs.String(), "re-download offer answered") {
		t.Fatalf("log:\n%s", e.logs.String())
	}
}

func TestAFailedReaddLeavesTheOfferOpen(t *testing.T) {
	e := newEnv(t)
	_, f := e.imported(domain.StateImported)
	e.missing(f.Path, "missing", movie7)
	e.q.grabErr = errBoom
	if _, _, err := e.svc.AnswerOffer(e.ctx, e.offers("open")[0].ID, true); !errors.Is(err, errBoom) {
		t.Fatalf("grab: %v", err)
	}
	if len(e.offers("open")) != 1 {
		t.Fatal("still open")
	}
}

func TestANewDownloadForTheItemSupersedesItsOffer(t *testing.T) {
	e := newEnv(t)
	_, f := e.imported(domain.StateImported)
	e.missing(f.Path, "missing", movie7, domain.ItemRef{Kind: domain.KindMovie, ID: 8})
	e.downloadAt(torrent{name: "Failed", hash: hashOf("Failed")}, domain.StateFailed, domain.KindMovie, e.now.Add(time.Minute))
	e.downloadAt(torrent{name: "Older", hash: hashOf("Older")}, domain.StateDownloading, domain.KindMovie, e.now.Add(-time.Minute))
	e.downloadAt(torrent{name: "Same", hash: hashOf("Same")}, domain.StateDownloading, domain.KindMovie, e.now)
	e.sync()
	if got := e.offers("open"); len(got) != 2 {
		t.Fatalf("a failed, an older or a simultaneous download supersedes nothing: %+v", got)
	}
	e.downloadAt(torrent{name: "Newer", hash: hashOf("Newer")}, domain.StateImported, domain.KindMovie, e.now.Add(time.Minute))
	e.now = e.now.Add(time.Hour)
	e.sync()
	open := e.offers("open")
	if len(open) != 1 || open[0].Item.ID != 8 {
		t.Fatalf("open: %+v", open)
	}
	if got := e.offers(OfferSuperseded); len(got) != 1 || got[0].Item != movie7 {
		t.Fatalf("superseded: %+v", got)
	}
	if !strings.Contains(e.logs.String(), "re-download offer superseded") {
		t.Fatalf("log:\n%s", e.logs.String())
	}
}

func TestOffersReportAStoreError(t *testing.T) {
	e := newEnv(t)
	e.st.Close()
	if _, err := e.svc.Offers(e.ctx, ""); err == nil {
		t.Fatal("offers")
	}
	if _, _, err := e.svc.AnswerOffer(e.ctx, 1, false); err == nil || errors.Is(err, ErrNotFound) {
		t.Fatalf("answer: %v", err)
	}
	e.missing("/x.mkv", "missing", movie7) // logged, nothing else
}
