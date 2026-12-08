// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
)

func decode[T any](t *testing.T, resp *http.Response) T {
	t.Helper()
	var v T
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
		t.Fatalf("decode %d: %v", resp.StatusCode, err)
	}
	return v
}

func errorCode(t *testing.T, resp *http.Response) string {
	t.Helper()
	return decode[errorBody](t, resp).Error.Code
}

func deltasBody(t *testing.T, ds ...crdt.Delta) string {
	t.Helper()
	b, err := json.Marshal(deltasRequest{Deltas: ds})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestHelloAnswersWithThisNodesDocumentForTheSharedKinds(t *testing.T) {
	cfg := withPeer(nodeConfig("sa"), "ee", domain.KindMovie)
	cfg.Node.Name = "SA"
	s, _ := started(t, cfg, nil)
	tv := remoteWriter("cc", 1_700_000_000_000).Add(mustKey(t, "tv:tmdb:1399"))
	movie := remoteWriter("cc", 1_700_000_000_000).Add(mustKey(t, "movie:tmdb:603"))
	if _, err := s.mergeLocalForTest(tv, movie); err != nil {
		t.Fatal(err)
	}
	srv := peerServer(t, s)
	resp := call(t, srv, http.MethodPost, "/federation/v1/hello", "ee", "token-ee",
		`{"node":"ee","name":"EE","protocol":"1.0","mode":"observed-remove","kinds":["movie"],"vector":{"ee/movie":3},"unknown":1}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%d %s", resp.StatusCode, bodyOf(t, resp))
	}
	h := decode[Hello](t, resp)
	want := Hello{Node: "sa", Name: "SA", Protocol: Protocol, Mode: crdt.ObservedRemove, Kinds: []domain.MediaKind{domain.KindMovie},
		Vector: crdt.VersionVector{{Origin: "cc", Kind: domain.KindMovie}: 1}, Floor: crdt.VersionVector{}}
	if !sameJSON(h, want) {
		t.Fatalf("hello %+v", h)
	}
	if v, _ := s.d.Store.Vector(bg, "ee"); vectorOf(v)[crdt.Stream{Origin: "ee", Kind: domain.KindMovie}] != 3 {
		t.Fatalf("caller's vector not kept as its acknowledgement: %v", v)
	}
	if peers, _ := s.d.Store.Peers(bg); len(peers) != 1 || peers[0].NodeID != "ee" || peers[0].FirstHello == "" {
		t.Fatalf("peer row %+v", peers)
	}
}

func sameJSON(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return bytes.Equal(x, y)
}

func TestHelloRefusesABodyNamingAnotherNode(t *testing.T) {
	s, _ := started(t, withPeer(nodeConfig("sa"), "ee", domain.KindMovie), nil)
	resp := call(t, peerServer(t, s), http.MethodPost, "/federation/v1/hello", "ee", "token-ee", `{"node":"ff","protocol":"1.0"}`)
	if resp.StatusCode != http.StatusBadRequest || errorCode(t, resp) != "bad_request" {
		t.Fatalf("%d", resp.StatusCode)
	}
}

func TestDeltasAreMergedAndAcknowledged(t *testing.T) {
	s, _ := started(t, withPeer(nodeConfig("sa"), "ee", domain.KindMovie), nil)
	w := remoteWriter("ee", 1_700_000_000_000)
	k := mustKey(t, "movie:tmdb:603")
	resp := call(t, peerServer(t, s), http.MethodPost, "/federation/v1/deltas", "ee", "token-ee", deltasBody(t, w.Add(k), mustSet(t, w, k, "monitored", "true")))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%d %s", resp.StatusCode, bodyOf(t, resp))
	}
	if ack := decode[vectorBody](t, resp); ack.Vector[eeMovie] != 2 {
		t.Fatalf("ack %v", ack.Vector)
	}
}

func TestDeltasOfAKindNotSharedAreRejected(t *testing.T) {
	s, d := started(t, withPeer(nodeConfig("sa"), "ee", domain.KindMovie), nil)
	music := remoteWriter("ee", 1_700_000_000_000).Add(mustKey(t, "music:mb:"+artistMB))
	resp := call(t, peerServer(t, s), http.MethodPost, "/federation/v1/deltas", "ee", "token-ee", deltasBody(t, music))
	if resp.StatusCode != http.StatusBadRequest || errorCode(t, resp) != "kind_not_shared" || logged(t, d) != 0 {
		t.Fatalf("%d", resp.StatusCode)
	}
}

func TestMalformedAndOversizedBatchesAreRejected(t *testing.T) {
	s, _ := started(t, withPeer(nodeConfig("sa"), "ee", domain.KindMovie), nil)
	srv := peerServer(t, s)
	w := remoteWriter("ee", 1_700_000_000_000)
	many := make([]crdt.Delta, pageSize+1)
	for i := range many {
		many[i] = w.Add(mustKey(t, "movie:tmdb:603"))
	}
	for name, body := range map[string]string{
		"not json":     `{"deltas": [`,
		"bad key":      `{"deltas":[{"dot":{"origin":"ee","kind":"movie","counter":1},"stamp":"1700000000000.0000000000.ee","item":{"key":"movie:imdb:tt1"}}]}`,
		"too many":     deltasBody(t, many...),
		"bad vector":   `{"vector":{"nope":1}}`,
		"wrong method": "",
	} {
		path, method := "/federation/v1/deltas", http.MethodPost
		switch name {
		case "bad vector":
			path = "/federation/v1/sync"
		case "wrong method":
			method = http.MethodGet
		}
		resp := call(t, srv, method, path, "ee", "token-ee", body)
		want := http.StatusBadRequest
		if name == "wrong method" {
			want = http.StatusMethodNotAllowed
		}
		if resp.StatusCode != want {
			t.Errorf("%s: %d %s", name, resp.StatusCode, bodyOf(t, resp))
		}
	}
}

func TestBodiesAboveTheCapAreRefused(t *testing.T) {
	s, _ := started(t, withPeer(nodeConfig("sa"), "ee", domain.KindMovie), nil)
	big := `{"pad":"` + strings.Repeat("x", maxBody) + `"}`
	resp := call(t, peerServer(t, s), http.MethodPost, "/federation/v1/sync", "ee", "token-ee", big)
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("%d", resp.StatusCode)
	}
	var zipped bytes.Buffer
	zw := gzip.NewWriter(&zipped)
	_, _ = zw.Write([]byte(big))
	_ = zw.Close()
	req, _ := http.NewRequest(http.MethodPost, peerServer(t, s).URL+"/federation/v1/sync", &zipped)
	req.Header.Set(HeaderNode, "ee")
	req.Header.Set("Authorization", "Bearer token-ee")
	req.Header.Set("Content-Encoding", "gzip")
	r2, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r2.Body.Close()
	if r2.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("a small gzip body unpacking above the cap: %d", r2.StatusCode)
	}
}

func TestGzipBodiesAreAcceptedAndSent(t *testing.T) {
	s, _ := started(t, withPeer(nodeConfig("sa"), "ee", domain.KindMovie), nil)
	srv := peerServer(t, s)
	var zipped bytes.Buffer
	zw := gzip.NewWriter(&zipped)
	_, _ = zw.Write([]byte(`{"vector":{}}`))
	_ = zw.Close()
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/federation/v1/sync", &zipped)
	req.Header.Set(HeaderNode, "ee")
	req.Header.Set("Authorization", "Bearer token-ee")
	req.Header.Set("Content-Encoding", "gzip")
	req.Header.Set("Accept-Encoding", "gzip")
	resp, err := (&http.Transport{DisableCompression: true}).RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Encoding") != "gzip" {
		t.Fatalf("%d %q", resp.StatusCode, resp.Header.Get("Content-Encoding"))
	}
	zr, err := gzip.NewReader(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(zr)
	if !strings.Contains(string(b), `"deltas"`) {
		t.Fatalf("%s", b)
	}
}

func TestSyncPagesChangesAndKeepsTheCallersVector(t *testing.T) {
	cfg := withPeer(withPeer(nodeConfig("sa"), "ee", domain.KindMovie), "ff", domain.KindMovie, domain.KindTV)
	s, d := started(t, cfg, nil)
	w := remoteWriter("ee", 1_700_000_000_000)
	batch := make([]crdt.Delta, pageSize+1)
	for i := range batch {
		batch[i] = w.Add(mustKey(t, "movie:tmdb:603"))
	}
	if _, err := s.Merge(bg, "ee", batch); err != nil {
		t.Fatal(err)
	}
	srv := peerServer(t, s)
	first := decode[syncResponse](t, call(t, srv, http.MethodPost, "/federation/v1/sync", "ff", "token-ff", `{"vector":{}}`))
	if len(first.Deltas) != pageSize || !first.More || first.Vector[eeMovie] != uint64(pageSize+1) {
		t.Fatalf("first page %d more %v vector %v", len(first.Deltas), first.More, first.Vector)
	}
	if first.Deltas[0].Dot.Counter != 1 || first.Deltas[pageSize-1].Dot.Counter != uint64(pageSize) {
		t.Fatalf("page out of order")
	}
	second := decode[syncResponse](t, call(t, srv, http.MethodPost, "/federation/v1/sync", "ff", "token-ff",
		`{"vector":{"ee/movie":500}}`))
	if len(second.Deltas) != 1 || second.More || len(second.Snapshot) != 0 {
		t.Fatalf("second page %+v", second)
	}
	if v, _ := d.Store.Vector(bg, "ff"); vectorOf(v)[eeMovie] != 500 {
		t.Fatalf("acknowledgement %v", v)
	}
}

func TestSyncNamesKindsBelowTheFloorForASnapshot(t *testing.T) {
	cfg := withPeer(nodeConfig("sa"), "ee", domain.KindMovie, domain.KindTV)
	s, d := started(t, cfg, nil)
	if err := d.Store.SetFloor(bg, streamOf(eeMovie), 5); err != nil {
		t.Fatal(err)
	}
	resp := decode[syncResponse](t, call(t, peerServer(t, s), http.MethodPost, "/federation/v1/sync", "ee", "token-ee", `{"vector":{"ee/movie":4}}`))
	if len(resp.Snapshot) != 1 || resp.Snapshot[0] != domain.KindMovie {
		t.Fatalf("snapshot %v", resp.Snapshot)
	}
	resp = decode[syncResponse](t, call(t, peerServer(t, s), http.MethodPost, "/federation/v1/sync", "ee", "token-ee", `{"vector":{"ee/movie":5}}`))
	if len(resp.Snapshot) != 0 {
		t.Fatalf("at the floor: %v", resp.Snapshot)
	}
}
