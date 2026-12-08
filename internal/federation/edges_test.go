// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/testkit"
)

// singleJSON reports whether a body holds exactly one JSON value.
func singleJSON(t *testing.T, resp *http.Response) bool {
	t.Helper()
	dec := json.NewDecoder(resp.Body)
	var v any
	if dec.Decode(&v) != nil {
		return false
	}
	return errors.Is(dec.Decode(&v), io.EOF)
}

// ── peer authentication and pacing ──────────────────────────────────────────

func TestAPeerMustSendTheConfiguredTokenAsABearer(t *testing.T) {
	cfg := withPeer(withPeer(nodeConfig("sa"), "ee", domain.KindMovie), "ff", domain.KindMovie)
	ff := cfg.Peers["ff"]
	ff.Token = config.NewSecret("")
	cfg.Peers["ff"] = ff
	s, _ := started(t, cfg, nil)
	for node, auth := range map[string]string{"ee": "token-ee", "ff": "Bearer "} {
		req := httptest.NewRequest(http.MethodPost, "/federation/v1/sync", strings.NewReader(`{}`))
		req.Header.Set(HeaderNode, node)
		req.Header.Set("Authorization", auth)
		if _, ok := s.authenticate(req); ok {
			t.Errorf("%s with %q accepted", node, auth)
		}
	}
}

func TestTheLimiterSaysHowLongUntilTheNextToken(t *testing.T) {
	var l limiter
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	for i := range burst {
		if ok, wait := l.allow("ee", now); !ok || wait != 0 {
			t.Fatalf("request %d: %v %v", i, ok, wait)
		}
	}
	if ok, wait := l.allow("ee", now); ok || wait != 100*time.Millisecond {
		t.Fatalf("over the burst: %v %v", ok, wait)
	}
	if ok, wait := l.allow("ee", now.Add(50*time.Millisecond)); ok || wait < 49*time.Millisecond || wait > 51*time.Millisecond {
		t.Fatalf("half a token in: %v %v", ok, wait)
	}
	if retryAfter(0) != "1" || retryAfter(1500*time.Millisecond) != "2" {
		t.Fatalf("retry after %q %q", retryAfter(0), retryAfter(1500*time.Millisecond))
	}
}

// ── bootstrap ───────────────────────────────────────────────────────────────

func TestAnItemWantedAtTheJoinStampCountsAsBeforeTheJoin(t *testing.T) {
	s, _ := started(t, nodeConfig("sa"), nil)
	it := crdt.NewItem(mustKey(t, "movie:tmdb:1"))
	it.Fields["monitored"] = crdt.Register{Value: json.RawMessage("true"), Stamp: s.node.join}
	if !s.beforeJoin(it) {
		t.Fatal("the join stamp itself is after the join")
	}
}

func TestAFirstSearchOfAnOldItemArmsTheSearchTimer(t *testing.T) {
	s, d := started(t, nodeConfig("sa"), nil)
	k := mustKey(t, "movie:tmdb:1")
	it := crdt.NewItem(k)
	if err := s.do(bg, CmdEnqueueSearch, func(ctx context.Context) error { return s.queueFirstSearch(ctx, k, it) }); err != nil {
		t.Fatal(err)
	}
	if armed := d.Clock.(*manualClock).armed(); len(armed) != 1 {
		t.Fatalf("timers %v", armed)
	}
}

// ── outgoing requests ───────────────────────────────────────────────────────

func TestAHostWithoutAddressesIsNotPrivate(t *testing.T) {
	if privateHost("nas.lan", func(string) ([]net.IP, error) { return nil, nil }) {
		t.Fatal("an unresolved host counted as private")
	}
}

// answering is a peer transport that answers every request with fn.
func answering(fn func(*http.Request) (*http.Response, error)) func(string) Doer {
	return func(string) Doer { return doerFunc(fn) }
}

func peerHealthAfterRound(t *testing.T, url string, tweak func(*Deps)) string {
	t.Helper()
	cfg := withPeer(nodeConfig("sa"), "ee", domain.KindMovie)
	pe := cfg.Peers["ee"]
	pe.URL, pe.InsecureLan = url, true
	cfg.Peers["ee"] = pe
	s, d := started(t, cfg, tweak)
	_ = s.SyncAll(bg)
	return d.Health.(*healthLog).of(eeRef)
}

func TestTheConfiguredResolverFindsLanPeers(t *testing.T) {
	var asked string
	got := peerHealthAfterRound(t, "http://nas.lan:8090", func(d *Deps) {
		d.LookupIP = lookupFixed("172.16.9.20")
		d.HTTP = answering(func(r *http.Request) (*http.Response, error) {
			asked = r.URL.Host
			return nil, errors.New("offline")
		})
	})
	if asked != "nas.lan:8090" || !strings.HasPrefix(got, "unreachable: ") {
		t.Fatalf("asked %q, health %q", asked, got)
	}
}

type timeoutErr struct{}

func (timeoutErr) Error() string   { return "i/o timeout" }
func (timeoutErr) Timeout() bool   { return true }
func (timeoutErr) Temporary() bool { return true }

func answer200(header http.Header, body string) func(string) Doer {
	return answering(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Header: header, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
}

func TestPeerAnswerProblemsAreClassified(t *testing.T) {
	for name, c := range map[string]struct {
		http func(string) Doer
		want string
	}{
		"network timeout": {answering(func(*http.Request) (*http.Response, error) { return nil, timeoutErr{} }), "timeout: "},
		"broken gzip":     {answer200(http.Header{"Content-Encoding": {"gzip"}}, "not gzip"), "parse: "},
		"not json":        {answer200(http.Header{}, "not json"), "parse: unreadable answer: "},
	} {
		t.Run(name, func(t *testing.T) {
			got := peerHealthAfterRound(t, "http://10.0.0.5:8090", func(d *Deps) { d.HTTP = c.http })
			if !strings.HasPrefix(got, c.want) {
				t.Fatalf("health %q", got)
			}
		})
	}
}

// ── handshake ───────────────────────────────────────────────────────────────

func TestMajorVersionsAreDigitsDotDigits(t *testing.T) {
	for v, want := range map[string]string{"1.0": "1", "12.34": "12"} {
		if got, ok := major(v); !ok || got != want {
			t.Errorf("%q: %q %v", v, got, ok)
		}
	}
	for _, v := range []string{"1", "a.1", "1.a", "1.", ".1", ""} {
		if got, ok := major(v); ok || got != "" {
			t.Errorf("%q accepted as %q", v, got)
		}
	}
}

func TestAPeerKnownInAnotherModeIsGreetedBeforeAPush(t *testing.T) {
	p := newFakePeer(t)
	s, d := syncedWith(t, p)
	if err := d.Store.PutPeer(bg, store.FedPeer{NodeID: "ee", Mode: "grow-only", Kinds: "[]"}); err != nil {
		t.Fatal(err)
	}
	addLocal(t, s, 1)
	s.schedulePush()
	afterPushDelay(s, d)
	if got := p.requests(); !strings.HasPrefix(got, "/federation/v1/hello ") {
		t.Fatalf("requests %s", got)
	}
}

func TestAReplicationRequestFailingOnTheStoreAnswersOnce(t *testing.T) {
	st := testkit.Store(t)
	s, _ := started(t, withPeer(nodeConfig("sa"), "ee", domain.KindMovie), func(d *Deps) { d.Store = st.Federation() })
	srv := peerServer(t, s)
	_ = st.Close()
	resp := call(t, srv, http.MethodPost, "/federation/v1/sync", "ee", "token-ee", `{}`)
	if resp.StatusCode != http.StatusInternalServerError || !singleJSON(t, resp) {
		t.Fatalf("%d", resp.StatusCode)
	}
}

// ── the owner's API ─────────────────────────────────────────────────────────

func TestTheOwnersAPIListsTransfersAndTakesTheLargestPage(t *testing.T) {
	s, d := statusNode(t)
	transferAt(t, d, "peer-1", "movie:tmdb:1", "downloading", 10, time.Second)
	srv := uiServer(t, s, nil)
	if ts := decode[[]TransferView](t, send(t, srv, http.MethodGet, "/api/v1/federation/transfers", "")); len(ts) != 1 {
		t.Fatalf("transfers %+v", ts)
	}
	resp := send(t, srv, http.MethodGet, "/api/v1/federation/changes?limit="+strconv.Itoa(maxChanges), "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("the largest page: %d", resp.StatusCode)
	}
}

// A refused owner action answers its error and does nothing else: no
// round starts and no peer is recorded.
func TestOwnerActionsRefusedForBadInputDoNothing(t *testing.T) {
	s, d := statusNode(t)
	srv := uiServer(t, s, nil)
	for path, body := range map[string]string{
		"/api/v1/federation/peers/zz/forget": "",
		"/api/v1/federation/sync":            "{",
	} {
		resp := send(t, srv, http.MethodPost, path, body)
		if resp.StatusCode < 400 || !singleJSON(t, resp) {
			t.Errorf("%s: %d", path, resp.StatusCode)
		}
	}
	s.Settle()
	if peers, _ := d.Store.Peers(bg); slices.ContainsFunc(peers, func(p store.FedPeer) bool { return p.NodeID == "zz" }) {
		t.Error("an unknown peer was forgotten")
	}
	if st, _ := s.Status(bg); peerOf(st, "ee").Status != peerIdle {
		t.Errorf("a round ran: ee %+v", peerOf(st, "ee"))
	}
}

// ── merge ───────────────────────────────────────────────────────────────────

func TestHistoryCreditsTheNewestWriterInAnyOrder(t *testing.T) {
	k := mustKey(t, "movie:tmdb:1")
	old := mustSet(t, remoteWriter("ee", 1_000), k, "monitored", "true")
	newer := mustSet(t, remoteWriter("ff", 2_000), k, "monitored", "false")
	for _, ds := range [][]crdt.Delta{{old, newer}, {newer, old}} {
		if got := newestWriters(ds)[k]; got != "ff" {
			t.Errorf("credited %q", got)
		}
	}
}

func TestADuplicateOfAHeldChangeIsNotRelayedAgain(t *testing.T) {
	s, d := started(t, withPeer(nodeConfig("sa"), "ee", domain.KindMovie), func(d *Deps) { d.HTTP = func(string) Doer { return offline{} } })
	clock := d.Clock.(*manualClock)
	w := remoteWriter("ee", 1_700_000_000_000)
	k := mustKey(t, "movie:tmdb:603")
	_ = w.Add(k)
	held := mustSet(t, w, k, "monitored", "false")
	if _, err := s.Merge(bg, "ee", []crdt.Delta{held}); err != nil {
		t.Fatal(err)
	}
	afterPushDelay(s, d)
	if _, err := s.Merge(bg, "ee", []crdt.Delta{held}); err != nil {
		t.Fatal(err)
	}
	if armed := clock.armed(); slices.ContainsFunc(armed, func(at time.Time) bool { return at.Equal(clock.Now().Add(2 * time.Second)) }) {
		t.Fatalf("a push was scheduled: %v", armed)
	}
}

// ── search pacing ───────────────────────────────────────────────────────────

func TestAPaceOfOneSearchAnHour(t *testing.T) {
	cfg := nodeConfig("sa")
	cfg.SearchesPerHour = 1
	s, d, l := searchingNode(t, cfg)
	clock := d.Clock.(*manualClock)
	due := clock.Now().Add(10 * time.Minute)
	queue(t, s, replicated(t, s, d, "movie:tmdb:1", 1))
	queue(t, s, replicated(t, s, d, "tv:tmdb:2", 2))
	if armed := clock.armed(); len(armed) != 1 || !armed[0].Equal(due) {
		t.Fatalf("first slot %v", armed)
	}
	clock.fire(due)
	s.Settle()
	if got := l.searched(); len(got) != 1 {
		t.Fatalf("first hour %v", got)
	}
	if armed := clock.armed(); len(armed) != 1 || !armed[0].Equal(due.Add(time.Hour)) {
		t.Fatalf("next slot %v", armed)
	}
	clock.fire(due.Add(time.Hour))
	s.Settle()
	if got := l.searched(); len(got) != 2 {
		t.Fatalf("after an hour %v", got)
	}
}

func TestQueuedEntriesForNoLibraryItemAreDroppedUnsearched(t *testing.T) {
	s, d, l := searchingNode(t, nodeConfig("sa"))
	clock := d.Clock.(*manualClock)
	never := replicated(t, s, d, "movie:tmdb:1", 0)
	unseen := mustKey(t, "tv:tmdb:2")
	if _, err := s.mergeLocalForTest(remoteWriter("ee", 1_700_000_000_000).Add(unseen)); err != nil {
		t.Fatal(err)
	}
	queue(t, s, never)
	queue(t, s, unseen)
	if err := d.Store.QueueSearch(bg, store.FedSearch{ItemKey: "garbage", Due: clock.Now(), Reason: reasonHintWait}); err != nil {
		t.Fatal(err)
	}
	clock.fire(clock.Now().Add(time.Hour))
	s.Settle()
	if got := l.searched(); len(got) != 0 {
		t.Fatalf("searched %v", got)
	}
	for _, key := range []string{never.String(), unseen.String(), "garbage"} {
		if q, _ := d.Store.SearchQueued(bg, key); q {
			t.Errorf("%s left in the queue", key)
		}
	}
}

// ── the peer API ────────────────────────────────────────────────────────────

func TestPeerErrorsReadAsCodeAndMessage(t *testing.T) {
	if got := (apiError{http.StatusConflict, "mode_mismatch", "paused"}).Error(); got != "mode_mismatch: paused" {
		t.Fatalf("%q", got)
	}
}

func addsOf(t *testing.T, origin string, n int) []crdt.Delta {
	t.Helper()
	w := remoteWriter(origin, 1_700_000_000_000)
	out := make([]crdt.Delta, n)
	for i := range out {
		out[i] = w.Add(mustKey(t, "movie:tmdb:"+strconv.Itoa(i+1)))
	}
	return out
}

func TestAFullPageOfChangesIsTakenAndGivenWhole(t *testing.T) {
	s, _ := started(t, withPeer(nodeConfig("sa"), "ee", domain.KindMovie), nil)
	srv := peerServer(t, s)
	resp := call(t, srv, http.MethodPost, "/federation/v1/deltas", "ee", "token-ee", deltasBody(t, addsOf(t, "ee", pageSize)...))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("a full page: %d %s", resp.StatusCode, bodyOf(t, resp))
	}
	page := decode[syncResponse](t, call(t, srv, http.MethodPost, "/federation/v1/sync", "ee", "token-ee", `{"vector":{}}`))
	if len(page.Deltas) != pageSize || page.More {
		t.Fatalf("%d changes, more %v", len(page.Deltas), page.More)
	}
}

func TestPeerRequestBodies(t *testing.T) {
	s, _ := started(t, withPeer(nodeConfig("sa"), "ee", domain.KindMovie), nil)
	srv := peerServer(t, s)
	if resp := call(t, srv, http.MethodPost, "/federation/v1/deltas", "ee", "token-ee", "{"); resp.StatusCode != http.StatusBadRequest || !singleJSON(t, resp) {
		t.Fatalf("malformed: %d", resp.StatusCode)
	}
	full := `{"deltas":[]}`
	full += strings.Repeat(" ", maxBody-len(full))
	if resp := call(t, srv, http.MethodPost, "/federation/v1/deltas", "ee", "token-ee", full); resp.StatusCode != http.StatusOK {
		t.Fatalf("a body at the cap: %d", resp.StatusCode)
	}
}

// ── the worker ──────────────────────────────────────────────────────────────

func TestStopDisarmsTheTimers(t *testing.T) {
	s, d := started(t, nodeConfig("sa"), nil)
	s.schedulePush()
	s.Stop()
	if armed := d.Clock.(*manualClock).armed(); len(armed) != 0 {
		t.Fatalf("timers %v", armed)
	}
}

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string { l.mu.Lock(); defer l.mu.Unlock(); return l.b.String() }

func TestOnlyFailingBackgroundCommandsAreLogged(t *testing.T) {
	buf := &lockedBuffer{}
	s, _ := started(t, nodeConfig("sa"), func(d *Deps) { d.Log = slog.New(slog.NewTextHandler(buf, nil)) })
	done := make(chan struct{}, 2)
	s.post(CmdCaptureItem, func(context.Context) error { s.node.clock.Tick(); done <- struct{}{}; return nil })
	s.post(CmdCaptureItem, func(context.Context) error { done <- struct{}{}; return errors.New("boom") })
	<-done
	<-done
	_ = s.do(bg, CmdCaptureItem, func(context.Context) error { return nil })
	if log := buf.String(); strings.Count(log, "level=WARN") != 1 || !strings.Contains(log, "boom") {
		t.Fatalf("log:\n%s", log)
	}
}

// A caller that gives up while its command runs does not hold up the worker.
func TestACallerGivingUpMidCommandLeavesTheWorkerFree(t *testing.T) {
	s, _ := started(t, nodeConfig("sa"), nil)
	ctx, cancel := context.WithCancel(bg)
	returned := make(chan struct{})
	go func() {
		_ = s.do(ctx, CmdSyncRound, func(context.Context) error { cancel(); <-returned; return nil })
		close(returned)
	}()
	<-returned
	if err := s.do(bg, CmdSyncRound, func(context.Context) error { return nil }); err != nil {
		t.Fatal(err)
	}
}

// ── full state ──────────────────────────────────────────────────────────────

func TestStateLimits(t *testing.T) {
	s, _ := started(t, withPeer(nodeConfig("sa"), "ee", domain.KindMovie), nil)
	if _, err := s.mergeLocalForTest(addsOf(t, "cc", 3)...); err != nil {
		t.Fatal(err)
	}
	srv := peerServer(t, s)
	get := func(limit string) *http.Response {
		return call(t, srv, http.MethodGet, "/federation/v1/state?kind=movie&limit="+limit, "ee", "token-ee", "")
	}
	for _, bad := range []string{"0", "-1"} {
		if resp := get(bad); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("limit %s: %d", bad, resp.StatusCode)
		}
	}
	if one := decode[stateResponse](t, get("1")); len(one.Items) != 1 || one.Next == "" {
		t.Fatalf("limit 1: %+v", one)
	}
	if all := decode[stateResponse](t, get("3")); len(all.Items) != 3 || all.Next != "" {
		t.Fatalf("limit 3: %+v", all)
	}
}

// onePageSnapshot is a peer that sends the movies of adds as one state page
// covering vector.
func onePageSnapshot(t *testing.T, vector crdt.VersionVector, adds ...crdt.Delta) *fakePeer {
	t.Helper()
	p := newFakePeer(t)
	page := stateResponse{Vector: vector}
	for _, a := range adds {
		page.Items = append(page.Items, a.Item)
	}
	p.pages = []syncResponse{{Deltas: []crdt.Delta{}, Snapshot: []domain.MediaKind{domain.KindMovie}, Vector: vector}}
	p.states = []stateResponse{page}
	p.vector = vector.Clone()
	return p
}

func TestAOnePageSnapshotIsFetchedOnceAndJoinedWhole(t *testing.T) {
	ds := addsOf(t, "ee", 2)
	p := onePageSnapshot(t, crdt.VersionVector{eeMovie: 2}, ds...)
	s, d := syncedWith(t, p)
	if err := s.SyncAll(bg); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(p.requests(), "/federation/v1/state"); n != 1 {
		t.Fatalf("%d state requests", n)
	}
	for _, a := range ds {
		if it, ok := storedItem(t, d, a.Item.Key.String()); !ok || !it.Present() {
			t.Fatalf("%s not joined", a.Item.Key)
		}
	}
}

func TestASnapshotAdoptsChangesAlreadyHeldAboveIt(t *testing.T) {
	ds := addsOf(t, "ee", 3)
	p := onePageSnapshot(t, crdt.VersionVector{eeMovie: 2}, ds[:2]...)
	s, d := syncedWith(t, p)
	if _, err := s.Merge(bg, "ee", ds[2:]); err != nil {
		t.Fatal(err)
	}
	if err := s.SyncAll(bg); err != nil {
		t.Fatal(err)
	}
	if v, _ := d.Store.Vector(bg, ""); vectorOf(v)[eeMovie] != 3 {
		t.Fatalf("seen %v", v)
	}
}

func TestASnapshotDoesNotReviveAnItemCompactedHere(t *testing.T) {
	w := remoteWriter("ee", 1_700_000_000_000)
	k := mustKey(t, "movie:tmdb:603")
	add := w.Add(k)
	rm, _ := w.Remove(k, []crdt.Dot{add.Dot})
	p := onePageSnapshot(t, crdt.VersionVector{eeMovie: 1}, add)
	s, d := syncedWith(t, p)
	if _, err := s.Merge(bg, "ee", []crdt.Delta{add, rm}); err != nil {
		t.Fatal(err)
	}
	if err := d.Store.SetVector(bg, "ee", store.FedVector{eeMovieStream: 2}); err != nil {
		t.Fatal(err)
	}
	if err := s.Compact(bg); err != nil {
		t.Fatal(err)
	}
	p.pages[0].Vector = crdt.VersionVector{eeMovie: 2}
	_ = s.SyncAll(bg)
	if it, _ := storedItem(t, d, k.String()); it.Present() {
		t.Fatalf("revived: %+v", it)
	}
}

// ── compaction ──────────────────────────────────────────────────────────────

func TestCompactionReachesEveryRemovedItem(t *testing.T) {
	s, d := started(t, withPeer(nodeConfig("sa"), "ee", domain.KindMovie), nil)
	w := remoteWriter("ee", 1_700_000_000_000)
	var ds []crdt.Delta
	for _, key := range []string{"movie:tmdb:1", "movie:tmdb:2"} {
		k := mustKey(t, key)
		add := w.Add(k)
		rm, _ := w.Remove(k, []crdt.Dot{add.Dot})
		ds = append(ds, add, rm)
	}
	if _, err := s.Merge(bg, "ee", ds); err != nil {
		t.Fatal(err)
	}
	if err := d.Store.SetVector(bg, "ee", store.FedVector{eeMovieStream: 4}); err != nil {
		t.Fatal(err)
	}
	if err := s.Compact(bg); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"movie:tmdb:1", "movie:tmdb:2"} {
		if it, _ := storedItem(t, d, key); len(it.Removed) != 0 {
			t.Errorf("%s kept its tombstones: %+v", key, it)
		}
	}
}
