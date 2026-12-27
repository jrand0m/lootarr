// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation"
	"github.com/jrand0m/lootarr/internal/federation/fedtest"
	"github.com/jrand0m/lootarr/internal/federation/peerdl"
	"github.com/jrand0m/lootarr/internal/rules"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/testkit"
)

// manifestPeer answers manifest requests for the units it holds.
type manifestPeer struct {
	mu   sync.Mutex
	held map[string]peerdl.Manifest // item key + "|" + unit
	asks int
}

func (p *manifestPeer) Do(r *http.Request) (*http.Response, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.asks++
	key := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/federation/v1/items/"), "/manifest")
	m, ok := p.held[key+"|"+r.URL.Query().Get("unit")]
	if !ok || r.Header.Get("Authorization") != "Bearer t" {
		return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(strings.NewReader(""))}, nil
	}
	body, _ := json.Marshal(m)
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(body))}, nil
}

func (p *manifestPeer) hold(key, unit, release string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.held[key+"|"+unit] = peerdl.Manifest{Item: key, Unit: unit, Release: release, ETag: "e1",
		Files: []peerdl.ManifestFile{{Name: "m.mkv", Size: 8 << 30, SHA256: strings.Repeat("a", 64)}}}
}

type fallbackNode struct {
	*node
	q    *fedtest.Queue
	f    *hintSearcher
	peer *manifestPeer
	rule *rules.Runner
}

// newFallbackNode is node sa whose peer ee holds files; policy is ee's
// stalled fallback.
func newFallbackNode(t *testing.T, policy string) *fallbackNode {
	t.Helper()
	return newFallbackNodeWith(t, config.PeerFallback{Stalled: policy, NotFound: "off", AfterMisses: 3}, nil)
}

// newFallbackNodeWith is node sa whose peer ee has the fallback settings fb.
func newFallbackNodeWith(t *testing.T, fb config.PeerFallback, more func(*federation.Deps)) *fallbackNode {
	t.Helper()
	staging := t.TempDir()
	fn := &fallbackNode{node: newNode(t, func(c *config.Federation) {
		p := c.Peers["ee"]
		p.Fallback = fb
		c.Peers["ee"] = p
		c.Transfers.StagingDir = staging
	}), q: fedtest.NewQueue(), f: newHintSearcher(), peer: &manifestPeer{held: map[string]peerdl.Manifest{}}}
	fn.rule = rules.New(testkit.Store(t).Rules(), fn.events, fn.clock.Now)
	fn.deps = func(d *federation.Deps) {
		d.Queue, d.Search, d.Rules = fn.q, fn.f, fn.rule
		d.HTTP = func(string) federation.Doer { return fn.peer }
		if more != nil {
			more(d)
		}
	}
	fn.start()
	if err := fn.rule.Register(federation.PeerFallbackRule(func() *federation.Service { return fn.s })); err != nil {
		t.Fatal(err)
	}
	return fn
}

// dead puts a torrent for items in the queue that has shown no life for
// three days.
func (fn *fallbackNode) dead(items ...domain.ItemRef) store.StoredDownload {
	fn.t.Helper()
	d := store.StoredDownload{Download: domain.Download{Downloader: "qbit", DownloadID: "abc", Protocol: domain.ProtoTorrent,
		Kind: domain.KindMovie, State: domain.StateStalled, Size: 8 << 30, AddedAt: fn.clock.Now().Add(-72 * time.Hour)}}
	for _, it := range items {
		d.Links = append(d.Links, domain.DownloadLink{Item: it, Status: domain.LinkPending})
	}
	d.ID = fn.q.Put(d, domain.Grab{Kind: domain.KindMovie, ItemRefs: items})
	d.GrabID = d.ID
	return d
}

func (fn *fallbackNode) movie() domain.ItemRef {
	fn.t.Helper()
	fn.receive(fn.from("ee").Add(key2(fn.t, movieKey)))
	m, ok := fn.lib.Movies().ByTMDB(603)
	if !ok {
		fn.t.Fatal("movie not applied")
	}
	return m.Ref()
}

func TestStalledDownloadIsFetchedFromAPeer(t *testing.T) {
	fn := newFallbackNode(t, "automatic")
	m := fn.movie()
	fn.peer.hold(movieKey, "", "The.Matrix.1999.1080p.BluRay")
	d := fn.dead(m)
	fn.s.AfterPoll(bg, []store.StoredDownload{d})
	_, grabbed, _ := fn.f.snapshot()
	if len(grabbed) != 1 {
		t.Fatalf("grabbed %+v", grabbed)
	}
	g := grabbed[0]
	if g.Replaces != d.ID || g.Downloader != federation.PeerDownloader || g.Release.Protocol != domain.ProtoPeer ||
		g.Release.Title != "The.Matrix.1999.1080p.BluRay" || g.Release.Size != 8<<30 || g.Payload == nil ||
		g.Payload.Kind != peerdl.PayloadKind || g.Payload.URL != peerdl.PeerURL("ee", movieKey, "", d.ID) {
		t.Fatalf("peer grab %+v %+v", g, g.Payload)
	}

	// the transfer now stands in for the download: no second grab
	if err := fn.st.PutTransfer(bg, store.FedTransfer{ClientID: "peer-1", ItemKey: movieKey, Peer: "ee", Category: "movies",
		Folder: "/x", State: "downloading", Replaces: d.ID}); err != nil {
		t.Fatal(err)
	}
	fn.s.AfterPoll(bg, []store.StoredDownload{d})
	if _, grabbed, _ := fn.f.snapshot(); len(grabbed) != 1 {
		t.Fatal("grabbed again while a transfer replaces the download")
	}
}

func TestTakeOverIsTheStallFallback(t *testing.T) {
	fn := newFallbackNode(t, "automatic")
	var fb automation.StallFallback = fn.s
	m := fn.movie()
	fn.peer.hold(movieKey, "", "The.Matrix.1999.1080p.BluRay")
	if !fb.TakeOver(bg, fn.dead(m), automation.StallFinding{Rule: automation.RuleStalled}) {
		t.Fatal("not taken over")
	}
	other := fn.dead(domain.ItemRef{Kind: domain.KindMovie, ID: 999})
	if fb.TakeOver(bg, other, automation.StallFinding{Rule: automation.RuleStalled}) {
		t.Fatal("took over a download of an item that is not replicated")
	}
}

func TestStalledDownloadWithManualFallbackIsOffered(t *testing.T) {
	fn := newFallbackNode(t, "manual")
	m := fn.movie()
	fn.peer.hold(movieKey, "", "The.Matrix.1999.1080p.BluRay")
	fn.s.AfterPoll(bg, []store.StoredDownload{fn.dead(m)})
	if _, grabbed, _ := fn.f.snapshot(); len(grabbed) != 0 {
		t.Fatal("manual fallback grabbed")
	}
	offers, _ := fn.st.Offers(bg, movieKey)
	if len(offers) != 1 || offers[0].Peer != "ee" || offers[0].Reason != "stalled" || offers[0].Unit != "" {
		t.Fatalf("offers %+v", offers)
	}
}

func TestNoFallbackWithoutADeadDownloadAndAHolder(t *testing.T) {
	cases := map[string]func(fn *fallbackNode) store.StoredDownload{
		"alive": func(fn *fallbackNode) store.StoredDownload {
			d := fn.dead(fn.movie())
			at := fn.clock.Now().Add(-time.Hour)
			d.LastActivityAt = &at
			return d
		},
		"peer download": func(fn *fallbackNode) store.StoredDownload {
			d := fn.dead(fn.movie())
			d.Protocol = domain.ProtoPeer
			return d
		},
		"peer has no files": func(fn *fallbackNode) store.StoredDownload {
			fn.peer.mu.Lock()
			fn.peer.held = map[string]peerdl.Manifest{}
			fn.peer.mu.Unlock()
			return fn.dead(fn.movie())
		},
		"profile rejects": func(fn *fallbackNode) store.StoredDownload {
			fn.f.reject["The.Matrix.1999.1080p.BluRay"] = "quality not wanted"
			return fn.dead(fn.movie())
		},
		"pack of several items": func(fn *fallbackNode) store.StoredDownload {
			return fn.dead(fn.movie(), domain.ItemRef{Kind: domain.KindMovie, ID: 999})
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			fn := newFallbackNode(t, "automatic")
			fn.peer.hold(movieKey, "", "The.Matrix.1999.1080p.BluRay")
			fn.s.AfterPoll(bg, []store.StoredDownload{setup(fn)})
			if _, grabbed, _ := fn.f.snapshot(); len(grabbed) != 0 {
				t.Fatalf("grabbed %+v", grabbed)
			}
		})
	}
	for _, policy := range []string{"off", ""} {
		fn := newFallbackNode(t, policy)
		fn.peer.hold(movieKey, "", "The.Matrix.1999.1080p.BluRay")
		fn.s.AfterPoll(bg, []store.StoredDownload{fn.dead(fn.movie())})
		if _, grabbed, _ := fn.f.snapshot(); len(grabbed) != 0 || fn.peer.asks != 0 {
			t.Fatalf("policy %q: grabbed %d, asked the peer %d times", policy, len(grabbed), fn.peer.asks)
		}
	}
}

// peerCopy records that the peer transfer replacing dead was imported
// with items.
func (fn *fallbackNode) peerCopy(dead int64, items ...domain.ItemRef) {
	fn.t.Helper()
	if err := fn.st.PutTransfer(bg, store.FedTransfer{ClientID: "peer-1", ItemKey: movieKey, Peer: "ee", Category: "movies",
		Folder: "/x", State: "completed", Replaces: dead}); err != nil {
		fn.t.Fatal(err)
	}
	d := store.StoredDownload{Download: domain.Download{Downloader: federation.PeerDownloader, DownloadID: "peer-1",
		Protocol: domain.ProtoPeer, Kind: domain.KindMovie, State: domain.StateImported}}
	for _, it := range items {
		d.Links = append(d.Links, domain.DownloadLink{Item: it, Status: domain.LinkImported})
	}
	id := fn.q.Put(d, domain.Grab{Kind: domain.KindMovie, ItemRefs: items})
	out := domain.ImportOutcome{DownloadID: id, Status: domain.ImportImported}
	fn.s.OnQueueEvent(bg, domain.Event{Type: domain.EvImportCompleted, Data: domain.ImportEventData{Outcome: out}})
}

func TestTheDeadDownloadIsRemovedAfterThePeerCopyIsImported(t *testing.T) {
	fn := newFallbackNode(t, "automatic")
	m := fn.movie()
	d := fn.dead(m)
	fn.peerCopy(d.ID, m)
	removed := fn.q.Removed()
	if len(removed) != 1 || removed[0] != (fedtest.Removal{ID: d.ID, Cause: "peer_fallback", DeleteFiles: true, Blocklist: true}) {
		t.Fatalf("removed %+v", removed)
	}
	acts, _, _ := fn.rule.Actions(bg, 0, 10)
	if len(acts) != 1 || acts[0].RuleID != federation.RulePeerFallback || acts[0].Status != "acted" || acts[0].Evidence["peer"] != "ee" {
		t.Fatalf("rule actions %+v", acts)
	}
}

func TestTheDeadDownloadIsKeptWhenItRevivedOrCoversMore(t *testing.T) {
	cases := map[string]func(fn *fallbackNode, d store.StoredDownload, m domain.ItemRef){
		"revived": func(fn *fallbackNode, d store.StoredDownload, m domain.ItemRef) {
			d.State, d.Seeders = domain.StateDownloading, 4
			at := fn.clock.Now()
			d.LastActivityAt = &at
			fn.q.Update(d)
			fn.peerCopy(d.ID, m)
		},
		"completed": func(fn *fallbackNode, d store.StoredDownload, m domain.ItemRef) {
			at := fn.clock.Now()
			d.CompletedAt = &at
			fn.q.Update(d)
			fn.peerCopy(d.ID, m)
		},
		"covers other items": func(fn *fallbackNode, d store.StoredDownload, m domain.ItemRef) {
			d.Links = append(d.Links, domain.DownloadLink{Item: domain.ItemRef{Kind: domain.KindMovie, ID: 999}, Status: domain.LinkPending})
			fn.q.Update(d)
			fn.peerCopy(d.ID, m)
		},
	}
	for name, run := range cases {
		t.Run(name, func(t *testing.T) {
			fn := newFallbackNode(t, "automatic")
			m := fn.movie()
			run(fn, fn.dead(m), m)
			if removed := fn.q.Removed(); len(removed) != 0 {
				t.Fatalf("removed %+v", removed)
			}
		})
	}
}

func TestAnImportNotFromAPeerRemovesNothing(t *testing.T) {
	fn := newFallbackNode(t, "automatic")
	m := fn.movie()
	d := fn.dead(m)
	id := fn.q.Put(store.StoredDownload{Download: domain.Download{Downloader: "qbit", DownloadID: "other", Protocol: domain.ProtoTorrent}},
		domain.Grab{Kind: domain.KindMovie, ItemRefs: []domain.ItemRef{m}})
	out := domain.ImportOutcome{DownloadID: id, Status: domain.ImportImported}
	fn.s.OnQueueEvent(bg, domain.Event{Type: domain.EvImportCompleted, Data: domain.ImportEventData{Outcome: out}})
	if removed := fn.q.Removed(); len(removed) != 0 {
		t.Fatalf("removed %+v (dead download %d)", removed, d.ID)
	}
}

func TestAfterPollChecksTheStagingFolder(t *testing.T) {
	fn := newFallbackNode(t, "automatic")
	staging := fn.cfg.Transfers.StagingDir
	other := store.StoredDownload{Download: domain.Download{Protocol: domain.ProtoTorrent, SavePath: staging + "/.."}}
	fn.s.AfterPoll(bg, []store.StoredDownload{other})
	dl, _ := fn.s.Downloader()
	if err := dl.Test(bg); err == nil {
		t.Fatal("staging inside a save path was not refused")
	}
	own := store.StoredDownload{Download: domain.Download{Protocol: domain.ProtoPeer, SavePath: staging + "/.."}}
	fn.s.AfterPoll(bg, []store.StoredDownload{own})
	if err := dl.Test(bg); err != nil {
		t.Fatalf("its own downloads count as another client: %v", err)
	}
}

func TestOnlyPeersThatAllowItAreUsed(t *testing.T) {
	fn := newFallbackNode(t, "off")
	fn.cfg.Peers["ff"] = config.FederationPeer{ID: "ff", Name: "FF", URL: "https://ff.example", Token: config.NewSecret("t"),
		Kinds: []domain.MediaKind{domain.KindMovie}, Fallback: config.PeerFallback{Stalled: "automatic"}}
	m := fn.movie()
	fn.peer.hold(movieKey, "", "The.Matrix.1999.1080p.BluRay")
	d := fn.dead(m)
	fn.s.AfterPoll(bg, []store.StoredDownload{d})
	_, grabbed, _ := fn.f.snapshot()
	if len(grabbed) != 1 || grabbed[0].Payload.URL != peerdl.PeerURL("ff", movieKey, "", d.ID) {
		t.Fatalf("grabbed %+v", grabbed)
	}
}

func TestPeerFallbackRuleDescribesItself(t *testing.T) {
	rule := federation.PeerFallbackRule(func() *federation.Service { return nil })
	if rule.Subject != "download" || rule.Trigger != "when a copy from a peer is imported" ||
		rule.Description != "Removes a dead download once a copy fetched from a peer is imported" {
		t.Fatalf("%+v", rule)
	}
}

func TestADownloadWhoseStorageIsAwayIsNotDead(t *testing.T) {
	gone, back := true, time.Time{}
	fn := newFallbackNodeWith(t, config.PeerFallback{Stalled: "automatic", NotFound: "off"}, func(d *federation.Deps) {
		d.Storage = testkit.TakeAway(&gone, "/movies", domain.KindMovie)
		d.ReturnedAt = func(domain.MediaKind, ...string) time.Time { return back }
	})
	fn.peer.hold(movieKey, "", "The.Matrix.1999.1080p.BluRay")
	d := fn.dead(fn.movie())
	poll := func(want int, when string) {
		t.Helper()
		fn.s.AfterPoll(bg, []store.StoredDownload{d})
		if _, grabbed, _ := fn.f.snapshot(); len(grabbed) != want {
			t.Fatalf("%s: %+v", when, grabbed)
		}
	}
	poll(0, "away")
	gone, back = false, fn.clock.Now().Add(-time.Hour)
	poll(0, "just back")
	back = fn.clock.Now().Add(-49 * time.Hour)
	poll(1, "idle since")
}
