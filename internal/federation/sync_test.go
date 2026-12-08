// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
)

// fakePeer is a scripted peer "ee": it answers hello with its vector, sync
// with queued pages, and records every request.
type fakePeer struct {
	id       string
	kinds    []domain.MediaKind
	answer   func(*Hello)    // edits the hello answer
	refuse   *apiError       // the answer to hello instead
	states   []stateResponse // state pages, in order; none left answers 500
	mu       sync.Mutex
	srv      *httptest.Server
	fail     int // answer this many requests with 500 first
	pages    []syncResponse
	vector   crdt.VersionVector
	paths    []string
	pushed   []crdt.Delta
	sentSeen []crdt.VersionVector
}

func newFakePeer(t *testing.T) *fakePeer { return newFakePeerAs(t, "ee", domain.KindMovie) }

// newFakePeerAs is a scripted peer with another node id and kinds.
func newFakePeerAs(t *testing.T, id string, kinds ...domain.MediaKind) *fakePeer {
	p := &fakePeer{id: id, kinds: kinds, vector: crdt.VersionVector{}}
	p.srv = httptest.NewServer(http.HandlerFunc(p.serve))
	t.Cleanup(p.srv.Close)
	return p
}

func (p *fakePeer) serve(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	body, _ := readBody(w, r)
	p.paths = append(p.paths, r.URL.Path)
	if r.Header.Get(HeaderNode) != "sa" || r.Header.Get("Authorization") != "Bearer token-"+p.id {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if p.fail > 0 {
		p.fail--
		writeError(w, apiError{http.StatusInternalServerError, "internal", "down"})
		return
	}
	switch r.URL.Path {
	case "/federation/v1/hello":
		if p.refuse != nil {
			writeError(w, *p.refuse)
			return
		}
		h := Hello{Node: p.id, Protocol: Protocol, Mode: crdt.ObservedRemove, Kinds: p.kinds, Vector: p.vector}
		if p.answer != nil {
			p.answer(&h)
		}
		writeJSON(w, r, h)
	case "/federation/v1/sync":
		var in vectorBody
		_ = json.Unmarshal(body, &in)
		p.sentSeen = append(p.sentSeen, in.Vector)
		page := syncResponse{Deltas: []crdt.Delta{}, Vector: p.vector}
		if len(p.pages) > 0 {
			page, p.pages = p.pages[0], p.pages[1:]
		}
		writeJSON(w, r, page)
	case "/federation/v1/state":
		if len(p.states) == 0 {
			writeError(w, apiError{http.StatusInternalServerError, "internal", "gone"})
			return
		}
		page := p.states[0]
		p.states = p.states[1:]
		writeJSON(w, r, page)
	case "/federation/v1/deltas":
		var in deltasRequest
		_ = json.Unmarshal(body, &in)
		for _, d := range in.Deltas {
			p.pushed = append(p.pushed, d)
			p.vector[d.Dot.Stream] = max(p.vector[d.Dot.Stream], d.Dot.Counter)
		}
		writeJSON(w, r, vectorBody{Vector: p.vector})
	}
}

func (p *fakePeer) requests() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return strings.Join(p.paths, " ")
}

func (p *fakePeer) pushedDots() []crdt.Dot {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []crdt.Dot
	for _, d := range p.pushed {
		out = append(out, d.Dot)
	}
	return out
}

func (p *fakePeer) pushedCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.pushed)
}

// syncedWith starts "sa" sharing movies with the fake peer.
func syncedWith(t *testing.T, p *fakePeer) (*Service, *Deps) {
	t.Helper()
	cfg := withPeer(nodeConfig("sa"), "ee", domain.KindMovie)
	pe := cfg.Peers["ee"]
	pe.URL, pe.InsecureLan = p.srv.URL, true
	cfg.Peers["ee"] = pe
	return started(t, cfg, func(d *Deps) { d.HTTP = func(string) Doer { return p.srv.Client() } })
}

var eeRef = domain.IntegrationRef{Type: "peer", Key: "ee"}

func TestARoundSaysHelloPullsEveryPageAndPushesWhatThePeerLacks(t *testing.T) {
	p := newFakePeer(t)
	w := remoteWriter("ee", 1_700_000_000_000)
	k := mustKey(t, "movie:tmdb:603")
	p.pages = []syncResponse{
		{Deltas: []crdt.Delta{w.Add(k)}, More: true},
		{Deltas: []crdt.Delta{mustSet(t, w, k, "monitored", "true")}},
	}
	p.vector[eeMovie] = 2
	s, d := syncedWith(t, p)
	own := remoteWriter("sa", 1_700_000_000_000).Add(mustKey(t, "movie:tmdb:11"))
	if _, err := s.mergeLocalForTest(own); err != nil {
		t.Fatal(err)
	}
	if err := s.SyncAll(bg); err != nil {
		t.Fatal(err)
	}
	if got := p.requests(); got != "/federation/v1/hello /federation/v1/sync /federation/v1/sync /federation/v1/deltas" {
		t.Fatalf("requests %s", got)
	}
	if it, ok := storedItem(t, d, k.String()); !ok || !it.Present() || string(it.Fields["monitored"].Value) != "true" {
		t.Fatalf("pulled pages not merged: %+v", it)
	}
	if p.sentSeen[1][eeMovie] != 1 {
		t.Fatalf("second pull did not send the advanced vector: %v", p.sentSeen[1])
	}
	if p.pushedCount() != 1 || p.pushed[0].Dot != own.Dot {
		t.Fatalf("pushed %v", p.pushed)
	}
	if v, _ := d.Store.Vector(bg, "ee"); vectorOf(v)[crdt.Stream{Origin: "sa", Kind: domain.KindMovie}] != 1 {
		t.Fatalf("acknowledgement not kept: %v", v)
	}
	if h := d.Health.(*healthLog).of(eeRef); h != "ok" {
		t.Fatalf("health %q", h)
	}
	if peers, _ := d.Store.Peers(bg); len(peers) != 1 || peers[0].LastSyncAt == nil || peers[0].LastError != "" {
		t.Fatalf("peer row %+v", peers)
	}
	before := p.requests()
	_ = s.SyncAll(bg)
	if strings.Count(p.requests(), "deltas")-strings.Count(before, "deltas") != 0 {
		t.Fatal("pushed again what the peer acknowledged")
	}
}

func TestLocalChangesArePushedOnceAfterThePushDelay(t *testing.T) {
	p := newFakePeer(t)
	s, d := syncedWith(t, p)
	greeted(t, d, "ee")
	clock := d.Clock.(*manualClock)
	w := remoteWriter("sa", 1_700_000_000_000)
	for i := range 3 {
		if _, err := s.mergeLocalForTest(w.Add(mustKey(t, "movie:tmdb:"+string(rune('1'+i))))); err != nil {
			t.Fatal(err)
		}
		s.schedulePush()
	}
	if armed := clock.armed(); len(armed) != 1 || !armed[0].Equal(clock.Now().Add(2*time.Second)) {
		t.Fatalf("push timers %v", armed)
	}
	clock.fire(clock.Now().Add(time.Second))
	if p.pushedCount() != 0 {
		t.Fatal("pushed before the delay")
	}
	clock.fire(clock.Now().Add(time.Second))
	s.Settle()
	if p.pushedCount() != 3 || p.requests() != "/federation/v1/deltas" {
		t.Fatalf("pushed %d with %s", p.pushedCount(), p.requests())
	}
	s.schedulePush()
	if len(clock.armed()) != 1 {
		t.Fatal("no new push timer after the first fired")
	}
}

func TestAPushIsSentOnlyToPeersSharingTheKind(t *testing.T) {
	p := newFakePeer(t)
	s, d := syncedWith(t, p)
	greeted(t, d, "ee")
	clock := d.Clock.(*manualClock)
	if _, err := s.mergeLocalForTest(remoteWriter("sa", 1).Add(mustKey(t, "tv:tmdb:1399"))); err != nil {
		t.Fatal(err)
	}
	s.schedulePush()
	clock.fire(clock.Now().Add(time.Minute))
	s.Settle()
	if p.requests() != "" {
		t.Fatalf("a tv change went to a movie-only peer: %s", p.requests())
	}
}

func TestAFailingPeerBacksOffAndRecovers(t *testing.T) {
	p := newFakePeer(t)
	p.fail = 2
	s, d := syncedWith(t, p)
	clock, h := d.Clock.(*manualClock), d.Health.(*healthLog)
	start := clock.Now()
	if err := s.SyncAll(bg); err != nil {
		t.Fatal("one failing peer fails the job:", err)
	}
	if got := h.of(eeRef); !strings.HasPrefix(got, "server_error: ") {
		t.Fatalf("health %q", got)
	}
	if armed := clock.armed(); len(armed) != 1 || !armed[0].Equal(start.Add(30*time.Second)) {
		t.Fatalf("first retry %v", armed)
	}
	clock.fire(start.Add(30 * time.Second))
	s.Settle()
	if armed := clock.armed(); len(armed) != 1 || !armed[0].Equal(start.Add(90*time.Second)) {
		t.Fatalf("second retry %v", armed)
	}
	if peers, _ := d.Store.Peers(bg); len(peers) != 1 || !strings.Contains(peers[0].LastError, "down") {
		t.Fatalf("peer row %+v", peers)
	}
	clock.fire(start.Add(90 * time.Second))
	s.Settle()
	if got := h.of(eeRef); got != "ok" || len(clock.armed()) != 0 {
		t.Fatalf("after recovery health %q timers %v", got, clock.armed())
	}
}

func TestBackoffNeverExceedsTheSyncInterval(t *testing.T) {
	cfg := nodeConfig("sa")
	cfg.SyncInterval = 45 * time.Second
	for failures, want := range map[int]time.Duration{1: 30 * time.Second, 2: 45 * time.Second, 9: 45 * time.Second} {
		if got := retryDelay(cfg, failures); got != want {
			t.Errorf("%d failures: %v", failures, got)
		}
	}
}

func TestAnUnreachablePeerIsReported(t *testing.T) {
	p := newFakePeer(t)
	s, d := syncedWith(t, p)
	p.srv.Close()
	_ = s.SyncAll(bg)
	if got := d.Health.(*healthLog).of(eeRef); !strings.HasPrefix(got, "unreachable: ") {
		t.Fatalf("health %q", got)
	}
}

func TestAWrongTokenIsAnAuthProblem(t *testing.T) {
	p := newFakePeer(t)
	cfg := withPeer(nodeConfig("sa"), "ee", domain.KindMovie)
	pe := cfg.Peers["ee"]
	pe.URL, pe.InsecureLan, pe.Token = p.srv.URL, true, config.NewSecret("other")
	cfg.Peers["ee"] = pe
	s, d := started(t, cfg, func(d *Deps) { d.HTTP = func(string) Doer { return p.srv.Client() } })
	_ = s.SyncAll(bg)
	if got := d.Health.(*healthLog).of(eeRef); !strings.HasPrefix(got, "auth: ") {
		t.Fatalf("health %q", got)
	}
}

func TestAnInsecureAddressIsAConfigProblem(t *testing.T) {
	p := newFakePeer(t)
	cfg := withPeer(nodeConfig("sa"), "ee", domain.KindMovie)
	pe := cfg.Peers["ee"]
	pe.URL = p.srv.URL // http without insecureLan
	cfg.Peers["ee"] = pe
	s, d := started(t, cfg, func(d *Deps) { d.HTTP = func(string) Doer { return p.srv.Client() } })
	_ = s.SyncAll(bg)
	if got := d.Health.(*healthLog).of(eeRef); !strings.HasPrefix(got, "config: ") || p.requests() != "" {
		t.Fatalf("health %q requests %q", got, p.requests())
	}
}

func TestAPeerThatNeverSaidHelloIsGreetedBeforeAPush(t *testing.T) {
	p := newFakePeer(t)
	s, d := syncedWith(t, p)
	own := remoteWriter("sa", 1).Add(mustKey(t, "movie:tmdb:603"))
	if _, err := s.mergeLocalForTest(own); err != nil {
		t.Fatal(err)
	}
	s.schedulePush()
	afterPushDelay(s, d)
	if got := p.requests(); got != "/federation/v1/hello /federation/v1/sync /federation/v1/deltas" {
		t.Fatalf("requests %s", got)
	}
}
