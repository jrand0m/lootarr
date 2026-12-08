// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/health"
	"github.com/jrand0m/lootarr/internal/store"
)

// statusNode is "sa" with peers ee, ff and gg sharing movies; it issued
// two movie changes, ee acknowledged one, ff none, gg is paused.
func statusNode(t *testing.T) (*Service, *Deps) {
	t.Helper()
	cfg := withPeer(withPeer(withPeer(nodeConfig("sa"), "ee", domain.KindMovie), "ff", domain.KindMovie), "gg", domain.KindMovie)
	cfg.Node.Name = "SA"
	s, d := started(t, cfg, func(d *Deps) {
		d.HTTP = func(string) Doer { return offline{} }
		d.Health = health.New(nil, nil, nil)
	})
	w := remoteWriter(s.node.origin, 1_700_000_000_000)
	if _, err := s.mergeLocalForTest(w.Add(mustKey(t, "movie:tmdb:1")), w.Add(mustKey(t, "movie:tmdb:2"))); err != nil {
		t.Fatal(err)
	}
	synced := time.Date(2026, 3, 1, 11, 0, 0, 0, time.UTC)
	for _, p := range []store.FedPeer{
		{NodeID: "ee", Mode: "observed-remove", Protocol: "1.0", Kinds: `["movie"]`, LastSyncAt: &synced},
		{NodeID: "gg", Paused: pauseMode, Kinds: "[]"},
	} {
		if err := d.Store.PutPeer(bg, p); err != nil {
			t.Fatal(err)
		}
	}
	d.Health.OK(PeerRef("ee"))
	if err := d.Store.SetVector(bg, "ee", store.FedVector{{Origin: s.node.origin, Kind: "movie"}: 1}); err != nil {
		t.Fatal(err)
	}
	if err := d.Store.PutObserved(bg, store.FedObserved{ItemKey: "movie:tmdb:2", LocalKind: "movie", ApplyError: "metadata down",
		Projection: "{}", Dots: "[]", Pending: "{}"}); err != nil {
		t.Fatal(err)
	}
	// The scan at start has ended: tests may swap a library in without a scan
	// reaching the items they store.
	s.Settle()
	return s, d
}

func peerOf(st Status, id string) PeerStatus {
	for _, p := range st.Peers {
		if p.ID == id {
			return p
		}
	}
	return PeerStatus{}
}

func TestStatusShowsPeersLagPendingAndWhoHoldsCompaction(t *testing.T) {
	s, _ := statusNode(t)
	if err := s.Forget(bg, "ff"); err != nil {
		t.Fatal(err)
	}
	st, err := s.Status(bg)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Enabled || st.Node != (NodeStatus{ID: "sa", Name: "SA", Mode: "observed-remove", Protocol: Protocol}) {
		t.Fatalf("node %+v", st.Node)
	}
	ee, ff, gg := peerOf(st, "ee"), peerOf(st, "ff"), peerOf(st, "gg")
	if ee.Status != "idle" || ee.Health != domain.HealthOK || ee.Lag != 1 || ee.LastSyncAt == nil || ee.Mode != "observed-remove" ||
		!slices.Equal(ee.Kinds, []domain.MediaKind{domain.KindMovie}) || ee.URL != "https://ee.example" {
		t.Fatalf("ee %+v", ee)
	}
	if ff.Status != "forgotten" || !ff.Forgotten || ff.Lag != 2 {
		t.Fatalf("ff %+v", ff)
	}
	if gg.Status != "paused" || gg.Paused != pauseMode {
		t.Fatalf("gg %+v", gg)
	}
	if st.Pending != 1 || !slices.Equal(st.CompactionHeldBy, []string{"ee", "gg"}) {
		t.Fatalf("pending %d held by %v", st.Pending, st.CompactionHeldBy)
	}
}

func TestAFailingPeerIsBackingOff(t *testing.T) {
	s, _ := statusNode(t)
	_ = s.SyncAll(bg)
	if st, _ := s.Status(bg); peerOf(st, "ee").Status != "backing_off" {
		t.Fatalf("ee %+v", peerOf(st, "ee"))
	}
}

func TestChangesAreListedNewestFirstWithTheirOriginAndOperation(t *testing.T) {
	s, d := statusNode(t)
	clock := d.Clock.(*manualClock)
	w := remoteWriter("ee~k1", 1_700_000_000_000)
	k := mustKey(t, "movie:tmdb:1")
	rm, _ := w.Remove(k, []crdt.Dot{{Stream: crdt.Stream{Origin: s.node.origin, Kind: domain.KindMovie}, Counter: 1}})
	for _, ds := range []crdt.Delta{mustSet(t, w, k, "monitored", "false"), rm} {
		clock.fire(clock.Now().Add(time.Second))
		if _, err := s.Merge(bg, "ee", []crdt.Delta{ds}); err != nil {
			t.Fatal(err)
		}
	}
	page, err := s.Changes(bg, "", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 || page.Next == "" {
		t.Fatalf("first page %+v", page)
	}
	if c := page.Items[0]; c.Applied || c.Op != "remove" || c.Origin != "ee" || c.OriginName != "ee" || c.Kind != domain.KindMovie || c.ItemKey != k.String() {
		t.Fatalf("newest %+v", c)
	}
	if page.Items[1].Op != "edit" {
		t.Fatalf("second %+v", page.Items[1])
	}
	rest, _ := s.Changes(bg, page.Next, 10)
	if len(rest.Items) != 2 || rest.Next != "" || rest.Items[0].Op != "add" || rest.Items[0].OriginName != "SA" || !rest.Items[0].Applied {
		t.Fatalf("rest %+v", rest)
	}
	if _, err := s.Changes(bg, "x", 10); err == nil {
		t.Fatal("a malformed cursor was accepted")
	}
}

// A change of this node's earlier store names this node, but it is applied
// only if the library holds the item.
func TestAChangeOfAnEarlierIncarnationNamesThisNode(t *testing.T) {
	s, d := statusNode(t)
	clock := d.Clock.(*manualClock)
	clock.fire(clock.Now().Add(time.Second))
	if _, err := s.Merge(bg, "ee", []crdt.Delta{remoteWriter("sa~k0", 1_700_000_000_000).Add(mustKey(t, "movie:tmdb:7"))}); err != nil {
		t.Fatal(err)
	}
	page, err := s.Changes(bg, "", 1)
	if err != nil {
		t.Fatal(err)
	}
	if c := page.Items[0]; c.Origin != "sa" || c.OriginName != "SA" || c.Applied || c.ItemKey != "movie:tmdb:7" {
		t.Fatalf("change %+v", c)
	}
}

func TestChangesNameTheLibraryTitle(t *testing.T) {
	s, d := statusNode(t)
	lib := &titledMovies{title: "The Matrix"}
	d.Movies, s.d.Movies = lib, lib
	if err := d.Store.PutObserved(bg, store.FedObserved{ItemKey: "movie:tmdb:1", LocalKind: "movie", LocalID: 7,
		Projection: "{}", Dots: "[]", Pending: "{}"}); err != nil {
		t.Fatal(err)
	}
	page, _ := s.Changes(bg, "", 10)
	if got := page.Items[len(page.Items)-1]; got.Title != "The Matrix" || !got.Applied {
		t.Fatalf("%+v", got)
	}
	if got := page.Items[0]; got.Title != "movie:tmdb:2" {
		t.Fatalf("an item not in the library %+v", got)
	}
}

// titledMovies answers every movie with one title.
type titledMovies struct {
	Movies
	title string
}

func (m *titledMovies) Get(_ context.Context, id int64) (domain.Movie, error) {
	return domain.Movie{ID: id, Title: m.title}, nil
}

func TestTransfersAndOffersAreListed(t *testing.T) {
	s, d := statusNode(t)
	at := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	if err := d.Store.PutTransfer(bg, store.FedTransfer{ClientID: "peer-1", ItemKey: "movie:tmdb:1", Peer: "ee", Category: "movies",
		Folder: "/x", State: "downloading", Size: 1000, CreatedAt: at, UpdatedAt: at}); err != nil {
		t.Fatal(err)
	}
	if err := d.Store.SetTransferProgress(bg, "peer-1", store.FedProgress{State: "downloading", Done: 400, At: at.Add(4 * time.Second)}); err != nil {
		t.Fatal(err)
	}
	if err := d.Store.PutOffer(bg, store.FedOffer{ItemKey: "movie:tmdb:2", Peer: "ee", Reason: "not-found", Quality: "uhd", CreatedAt: at}); err != nil {
		t.Fatal(err)
	}
	ts, err := s.Transfers(bg)
	if err != nil || len(ts) != 1 {
		t.Fatalf("%+v %v", ts, err)
	}
	if tr := ts[0]; tr.DownloadID == 0 || tr.Peer != "ee" || tr.State != "downloading" || tr.Size != 1000 || tr.Done != 400 || tr.Rate != 100 {
		t.Fatalf("transfer %+v", tr)
	}
	os, err := s.Offers(bg)
	if err != nil || len(os) != 1 || os[0].Reason != "not-found" || os[0].Quality != "uhd" || os[0].Title != "movie:tmdb:2" {
		t.Fatalf("offers %+v %v", os, err)
	}
}

type titledTV struct{ TV }

func (titledTV) Series(_ context.Context, id int64) (domain.Series, error) {
	return domain.Series{ID: id, Title: "Show"}, nil
}

type titledMusic struct{ Music }

func (titledMusic) Artist(_ context.Context, id int64) (domain.Artist, error) {
	return domain.Artist{ID: id, Name: "Band"}, nil
}

func TestEveryKindNamesItsTitle(t *testing.T) {
	s, _ := statusNode(t)
	s.d.TV, s.d.Music = titledTV{}, titledMusic{}
	for kind, want := range map[domain.MediaKind]string{domain.KindTV: "Show", domain.KindMusic: "Band", domain.KindMovie: ""} {
		if got, _ := s.libraryTitle(bg, kind, 1); got != want {
			t.Errorf("%s: %q", kind, got)
		}
	}
}
