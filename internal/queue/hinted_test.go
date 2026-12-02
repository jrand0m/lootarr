package queue

import (
	"errors"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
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
