// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"net/http"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/store"
)

func TestStateIsPagedByKeyForSharedKindsOnly(t *testing.T) {
	s, _ := started(t, withPeer(nodeConfig("sa"), "ee", domain.KindMovie), nil)
	w := remoteWriter("cc", 1_700_000_000_000)
	for _, k := range []string{"movie:tmdb:3", "movie:tmdb:1", "movie:tmdb:2", "tv:tmdb:9"} {
		if _, err := s.mergeLocalForTest(w.Add(mustKey(t, k))); err != nil {
			t.Fatal(err)
		}
	}
	srv := peerServer(t, s)
	get := func(query string) *http.Response {
		return call(t, srv, http.MethodGet, "/federation/v1/state?"+query, "ee", "token-ee", "")
	}
	first := decode[stateResponse](t, get("kind=movie&limit=2"))
	if keysOf(first.Items) != "movie:tmdb:1 movie:tmdb:2" || first.Next != "movie:tmdb:2" {
		t.Fatalf("first page %s next %q", keysOf(first.Items), first.Next)
	}
	if first.Vector[crdt.Stream{Origin: "cc", Kind: domain.KindMovie}] != 3 || len(first.Vector) != 1 {
		t.Fatalf("vector %v", first.Vector)
	}
	last := decode[stateResponse](t, get("kind=movie&limit=2&after=movie:tmdb:2"))
	if keysOf(last.Items) != "movie:tmdb:3" || last.Next != "" {
		t.Fatalf("last page %s next %q", keysOf(last.Items), last.Next)
	}
	if resp := get("kind=tv"); resp.StatusCode != http.StatusBadRequest || errorCode(t, resp) != "kind_not_shared" {
		t.Fatalf("a kind not shared: %d", resp.StatusCode)
	}
	if resp := get("kind=movie&limit=x"); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("a bad limit: %d", resp.StatusCode)
	}
}

func keysOf(items []crdt.Item) string {
	var out []string
	for _, it := range items {
		out = append(out, it.Key.String())
	}
	return strings.Join(out, " ")
}

// snapshotPeer is a peer whose floor is above sa's view of the movie
// streams: its sync names movies for a snapshot, served in two pages
// whose second page's vector is newer than the first's.
func snapshotPeer(t *testing.T) (*fakePeer, crdt.VersionVector) {
	t.Helper()
	p := newFakePeer(t)
	w := remoteWriter("ee", 1_700_000_000_000)
	a, b := w.Add(mustKey(t, "movie:tmdb:1")), w.Add(mustKey(t, "movie:tmdb:2"))
	first := crdt.VersionVector{eeMovie: 2}
	p.pages = []syncResponse{{Deltas: []crdt.Delta{}, Snapshot: []domain.MediaKind{domain.KindMovie}, Vector: first}}
	p.states = []stateResponse{
		{Items: []crdt.Item{a.Item}, Next: "movie:tmdb:1", Vector: first},
		{Items: []crdt.Item{b.Item}, Vector: crdt.VersionVector{eeMovie: 7}},
	}
	p.vector[eeMovie] = 2
	return p, first
}

func TestASnapshotIsJoinedAndAdoptsTheFirstPagesVector(t *testing.T) {
	p, first := snapshotPeer(t)
	s, d := syncedWith(t, p)
	if err := s.SyncAll(bg); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"movie:tmdb:1", "movie:tmdb:2"} {
		if it, ok := storedItem(t, d, k); !ok || !it.Present() {
			t.Fatalf("%s not joined", k)
		}
	}
	if v, _ := d.Store.Vector(bg, ""); vectorOf(v)[eeMovie] != first[eeMovie] {
		t.Fatalf("seen vector %v, want the first page's", v)
	}
	if f, _ := d.Store.Floor(bg); f[store.FedStream{Origin: "ee", Kind: "movie"}] != 2 {
		t.Fatalf("floor %v", f)
	}
	resp := decode[syncResponse](t, call(t, peerServer(t, s), http.MethodPost, "/federation/v1/sync", "ee", "token-ee", `{"vector":{}}`))
	if len(resp.Snapshot) != 1 {
		t.Fatalf("a caller below the raised floor is not sent to a snapshot: %+v", resp)
	}
}

func TestASnapshotBrokenMidwayPromisesNothing(t *testing.T) {
	p, _ := snapshotPeer(t)
	p.states = p.states[:1]
	s, d := syncedWith(t, p)
	_ = s.SyncAll(bg)
	if v, _ := d.Store.Vector(bg, ""); len(v) != 0 {
		t.Fatalf("seen vector raised before the last page: %v", v)
	}
	if f, _ := d.Store.Floor(bg); len(f) != 0 {
		t.Fatalf("floor raised before the last page: %v", f)
	}
	if it, ok := storedItem(t, d, "movie:tmdb:1"); !ok || !it.Present() {
		t.Fatal("the first page was not kept")
	}
}

func TestASnapshotPageDropsHintsThatCouldCarryCredentials(t *testing.T) {
	p, _ := snapshotPeer(t)
	w := remoteWriter("ee", 1_700_000_000_000)
	bad := crdt.Hint{Title: "Some.Release.2021.1080p", Protocol: domain.ProtoTorrent, Size: 4 << 30, Quality: "bluray-1080p",
		InfoHash: "aabbccddeeff00112233445566778899aabbccdd", Public: true, IndexerDef: "thepiratebay"}
	bad.Magnet, _ = crdt.BuildMagnet(bad.InfoHash, bad.Title, []string{"http://tracker.example/announce?passkey=x"})
	anyTracker := func(string) []string { return []string{"http://tracker.example/announce?passkey=x"} }
	h, err := w.PutHint(mustKey(t, "movie:tmdb:1"), "", bad, anyTracker)
	if err != nil {
		t.Fatal(err)
	}
	p.states[0].Items[0].Hints = h.Item.Hints
	s, d := syncedWith(t, p)
	if err := s.SyncAll(bg); err != nil {
		t.Fatal(err)
	}
	if it, ok := storedItem(t, d, "movie:tmdb:1"); !ok || len(it.Hints) != 0 {
		t.Fatalf("stored hints %+v", it.Hints)
	}
}
