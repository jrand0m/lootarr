// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package queue

import (
	"context"
	"errors"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
)

func TestGrabWithGivenPayloadSkipsResolve(t *testing.T) {
	e := newEnv(t)
	e.ix.err = errors.New("resolve must not run")
	rel := release("ee")
	rel.Indexers = nil // nothing to resolve through
	payload := plugin.Payload{Kind: "magnet", URL: "magnet:?xt=urn:btih:ee"}
	g, err := e.svc.Grab(ctx, GrabRequest{Kind: domain.KindMovie, Items: []domain.EventItem{movie}, Release: rel,
		Decision: domain.Decision{Accepted: true}, Origin: domain.OriginAutomatic, Payload: &payload})
	if err != nil || g.ID == 0 || len(e.dl.snaps) != 1 {
		t.Fatalf("a given payload is sent as is: %+v %v", g, err)
	}
}

func TestGrabWithoutPayloadStillResolves(t *testing.T) {
	e := newEnv(t)
	rel := release("ff")
	rel.Indexers = nil
	_, err := e.svc.Grab(ctx, GrabRequest{Kind: domain.KindMovie, Items: []domain.EventItem{movie}, Release: rel,
		Decision: domain.Decision{Accepted: true}, Origin: domain.OriginAutomatic})
	if err == nil || len(e.dl.snaps) != 0 {
		t.Fatalf("no payload and no indexer fails: %v", err)
	}
}

func TestGrabRecordsWhatItReplaces(t *testing.T) {
	e := newEnv(t)
	g, err := e.svc.Grab(ctx, GrabRequest{Kind: domain.KindMovie, Items: []domain.EventItem{movie}, Release: release("a1"),
		Decision: domain.Decision{Accepted: true}, Origin: domain.OriginAutomatic, Replaces: 42})
	if err != nil || g.Replaces != 42 {
		t.Fatalf("grab %+v err %v", g, err)
	}
	sent := e.rec.Of(domain.EvGrabSent)
	if len(sent) != 1 || sent[0].Data.(domain.GrabEventData).Replaces != 42 {
		t.Fatalf("grab.sent names the superseded download: %+v", sent)
	}
}

func TestRemoveAsAutomation(t *testing.T) {
	e := newEnv(t)
	d := e.grab(t, "b2")
	if err := e.svc.RemoveAs(ctx, d.ID, domain.ActorAutomation, "peer took over", "peer_fallback", RemoveOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, gone := e.dl.removed["B2"]; !gone && len(e.dl.removed) == 0 {
		t.Fatal("the client is told to remove it")
	}
	ev := e.rec.Of(domain.EvDownloadRemoved)
	if len(ev) != 1 {
		t.Fatalf("download.removed: %+v", ev)
	}
	data := ev[0].Data.(domain.DownloadEventData)
	if data.Cause != "peer_fallback" || data.Actor != domain.ActorAutomation || data.Reason != "peer took over" {
		t.Fatalf("cause and actor travel on the event: %+v", data)
	}
}

func TestQueuedQualitiesExceptLeavesOutOneDownload(t *testing.T) {
	e := newEnv(t)
	a, b := e.grab(t, "c1"), e.grab(t, "c2")
	all, _ := e.svc.QueuedQualities(ctx, movie.Ref)
	if len(all) != 2 {
		t.Fatalf("%v", all)
	}
	rest, err := e.svc.QueuedQualitiesExcept(ctx, movie.Ref, a.ID)
	if err != nil || len(rest) != 1 {
		t.Fatalf("one download is left out: %v %v", rest, err)
	}
	if err := e.svc.Transition(ctx, b.ID, domain.StateFailed, domain.ActorDownloader, "gone"); err != nil {
		t.Fatal(err)
	}
	if rest, _ := e.svc.QueuedQualitiesExcept(ctx, movie.Ref, b.ID); len(rest) != 1 {
		t.Fatalf("a download that no longer counts leaves nothing out: %v", rest)
	}
	if rest, _ := e.svc.QueuedQualitiesExcept(ctx, movie.Ref, 999); len(rest) != 1 {
		t.Fatalf("an unknown download leaves nothing out: %v", rest)
	}
}

// lookups answers the download and grab lookups the way a test says.
type lookups struct {
	Repo
	download func(store.StoredDownload) (store.StoredDownload, bool, error)
	grab     func(domain.Grab) (domain.Grab, bool, error)
}

func (r lookups) Download(ctx context.Context, id int64) (store.StoredDownload, bool, error) {
	d, ok, err := r.Repo.Download(ctx, id)
	if r.download != nil {
		return r.download(d)
	}
	return d, ok, err
}

func (r lookups) Grab(ctx context.Context, id int64) (domain.Grab, bool, error) {
	g, ok, err := r.Repo.Grab(ctx, id)
	if r.grab != nil {
		return r.grab(g)
	}
	return g, ok, err
}

func TestQueuedQualitiesExceptReportsALookupFailure(t *testing.T) {
	e := newEnv(t)
	a := e.grab(t, "c3")
	boom := errors.New("lookup failed")
	e.svc.d.Repo = lookups{Repo: e.svc.d.Repo, download: func(d store.StoredDownload) (store.StoredDownload, bool, error) { return d, true, boom }}
	if _, err := e.svc.QueuedQualitiesExcept(ctx, movie.Ref, a.ID); !errors.Is(err, boom) {
		t.Fatalf("the failure was swallowed: %v", err)
	}
	e.svc.d.Repo = lookups{Repo: e.svc.d.Repo.(lookups).Repo, grab: func(g domain.Grab) (domain.Grab, bool, error) { return g, true, boom }}
	if _, err := e.svc.QueuedQualitiesExcept(ctx, movie.Ref, a.ID); !errors.Is(err, boom) {
		t.Fatalf("the grab lookup failure was swallowed: %v", err)
	}
}

func TestQueuedQualitiesExceptKeepsEverythingWhenTheGrabIsGone(t *testing.T) {
	e := newEnv(t)
	for _, hash := range []string{"c4", "c5"} {
		if _, err := e.svc.Grab(ctx, GrabRequest{Kind: domain.KindMovie, Items: []domain.EventItem{movie}, Release: release(hash),
			Decision: domain.Decision{Accepted: true}, Origin: domain.OriginAutomatic}); err != nil {
			t.Fatal(err)
		}
	}
	list, _ := e.st.Queue().Downloads(ctx, domain.StateQueued)
	e.svc.d.Repo = lookups{Repo: e.svc.d.Repo, grab: func(domain.Grab) (domain.Grab, bool, error) { return domain.Grab{}, false, nil }}
	rest, err := e.svc.QueuedQualitiesExcept(ctx, movie.Ref, list[0].ID)
	if err != nil || len(rest) != 2 {
		t.Fatalf("a download whose grab is gone leaves nothing out: %v %v", rest, err)
	}
}

func TestQueuedQualitiesExceptIgnoresADownloadOfAnotherItem(t *testing.T) {
	e := newEnv(t)
	e.grab(t, "c1")
	other := domain.EventItem{Ref: domain.ItemRef{Kind: domain.KindMovie, ID: 2}, Title: "Other"}
	g, err := e.svc.Grab(ctx, GrabRequest{Kind: domain.KindMovie, Items: []domain.EventItem{other}, Release: release("c2"),
		Decision: domain.Decision{Accepted: true, Quality: "WEBDL-1080p"}, Origin: domain.OriginAutomatic})
	if err != nil {
		t.Fatal(err)
	}
	list, _ := e.st.Queue().Downloads(ctx, domain.StateQueued)
	var otherID int64
	for _, d := range list {
		if d.GrabID == g.ID {
			otherID = d.ID
		}
	}
	rest, err := e.svc.QueuedQualitiesExcept(ctx, movie.Ref, otherID)
	if err != nil || len(rest) != 1 {
		t.Fatalf("a download of another item leaves the list as it is: %v %v", rest, err)
	}
}

func TestRecordKeepsATorrentTheClientHoldsWithoutSending(t *testing.T) {
	e := newEnv(t)
	down := &domain.Downgrade{From: "2160p", To: "1080p"}
	req := GrabRequest{Kind: domain.KindMovie, Items: []domain.EventItem{movie}, Release: release("rr"),
		Decision: domain.Decision{Accepted: true, Downgrade: down}, Origin: domain.OriginInteractive, Replaces: 5}
	g, err := e.svc.Record(ctx, req, "qb", "RR")
	if err != nil || g.ID == 0 || g.Replaces != 5 || g.DownloadID != "rr" || g.Decision.Downgrade == nil || len(e.dl.snaps) != 0 {
		t.Fatalf("%+v %v (sent %d)", g, err, len(e.dl.snaps))
	}
	again, err := e.svc.Record(ctx, req, "qb", "rr")
	if err != nil || again.ID != g.ID {
		t.Fatalf("recording twice keeps one grab: %+v %v", again, err)
	}
	if sent := e.rec.Of(domain.EvGrabSent); len(sent) < 1 || sent[0].Data.(domain.GrabEventData).Downloader != "qb" {
		t.Fatalf("grab.sent: %+v", sent)
	}
	for _, key := range []domain.ObjectKey{"", "gone"} {
		if _, err := e.svc.Record(ctx, req, key, "rr"); !errors.Is(err, ErrNoDownloader) {
			t.Errorf("%q: %v", key, err)
		}
	}
}

func TestGrabOfAReleaseTheClientHoldsRecordsIt(t *testing.T) {
	e := newEnv(t)
	g, err := e.svc.Grab(ctx, GrabRequest{Kind: domain.KindMovie, Items: []domain.EventItem{movie}, Release: release("hh"),
		Decision: domain.Decision{Accepted: true}, Origin: domain.OriginAutomatic, Downloader: "qb", Held: "HH"})
	if err != nil || g.DownloadID != "hh" || len(e.dl.snaps) != 0 {
		t.Fatalf("%+v %v (sent %d)", g, err, len(e.dl.snaps))
	}
}
