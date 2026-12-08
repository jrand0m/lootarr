// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation_test

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation"
	"github.com/jrand0m/lootarr/internal/federation/peerdl"
	"github.com/jrand0m/lootarr/internal/rules"
	"github.com/jrand0m/lootarr/internal/store"
)

const matrixRelease = "The.Matrix.1999.1080p.BluRay"

var stalledFinding = automation.StallFinding{Rule: automation.RuleStalled}

// crowd is a fallback node with more peers, each answering on its own.
type crowd struct {
	*fallbackNode
	peers map[string]*manifestPeer
	logs  *bytes.Buffer
}

func newCrowd(t *testing.T, eePolicy string, more func(*federation.Deps)) *crowd {
	t.Helper()
	c := &crowd{peers: map[string]*manifestPeer{}, logs: &bytes.Buffer{}}
	c.fallbackNode = newFallbackNodeWith(t, config.PeerFallback{Stalled: eePolicy, NotFound: "off"}, func(d *federation.Deps) {
		d.Indexers = clubOnly{}
		d.Log = slog.New(slog.NewTextHandler(c.logs, nil))
		d.HTTP = func(id string) federation.Doer {
			if p, ok := c.peers[id]; ok {
				return p
			}
			return c.peer
		}
		if more != nil {
			more(d)
		}
	})
	return c
}

// join adds a peer sharing kinds with the stalled fallback policy.
func (c *crowd) join(id, policy string, kinds ...domain.MediaKind) *manifestPeer {
	c.cfg.Peers[id] = config.FederationPeer{ID: id, Name: id, URL: "https://" + id + ".example", Token: config.NewSecret("t"),
		Kinds: kinds, Fallback: config.PeerFallback{Stalled: policy}}
	c.peers[id] = &manifestPeer{held: map[string]peerdl.Manifest{}}
	return c.peers[id]
}

// hint records a hint of origin for the movie in the given quality.
func (c *crowd) hint(origin, quality string) {
	c.t.Helper()
	h := privateHint()
	h.Quality = quality
	d, err := c.from(origin).PutHint(key2(c.t, movieKey), "", h, clubOnly{}.Trackers)
	if err != nil {
		c.t.Fatal(err)
	}
	c.receive(d)
}

func (c *crowd) grabbedFrom() []string {
	_, grabbed, _ := c.f.snapshot()
	var out []string
	for _, g := range grabbed {
		out = append(out, strings.SplitN(strings.TrimPrefix(g.Payload.URL, "peer:"), "/", 2)[0])
	}
	return out
}

func TestTakeOverOfAnUnreplicatedItemAsksNoPeerAndLogsNothing(t *testing.T) {
	c := newCrowd(t, "automatic", nil)
	c.peer.hold(movieKey, "", matrixRelease)
	d := c.dead(domain.ItemRef{Kind: domain.KindMovie, ID: 999})
	if c.s.TakeOver(bg, d, stalledFinding) {
		t.Fatal("took over an unreplicated item")
	}
	if c.peer.asks != 0 || c.logs.Len() != 0 {
		t.Fatalf("asked the peer %d times, logged %q", c.peer.asks, c.logs.String())
	}
}

func TestTakeOverOfACorruptReplicaIsLogged(t *testing.T) {
	c := newCrowd(t, "automatic", nil)
	m := c.movie()
	obs := observed(t, c.node, movieKey)
	if err := c.st.DeleteObserved(bg, movieKey); err != nil {
		t.Fatal(err)
	}
	obs.ItemKey = "not-a-key"
	if err := c.st.PutObserved(bg, obs); err != nil {
		t.Fatal(err)
	}
	if c.s.TakeOver(bg, c.dead(m), stalledFinding) {
		t.Fatal("took over through a corrupt replica")
	}
	if !strings.Contains(c.logs.String(), "peer fallback") {
		t.Fatalf("logs %q", c.logs.String())
	}
}

func TestTakeOverIsFalseWhenOnlyAnOfferWasMade(t *testing.T) {
	c := newCrowd(t, "manual", nil)
	m := c.movie()
	c.peer.hold(movieKey, "", matrixRelease)
	if c.s.TakeOver(bg, c.dead(m), stalledFinding) {
		t.Fatal("an offer is not a transfer")
	}
	if offers, _ := c.st.Offers(bg, movieKey); len(offers) != 1 {
		t.Fatalf("offers %+v", offers)
	}
}

func TestTakeOverIsFalseWhenNoPeerHoldsTheUnit(t *testing.T) {
	c := newCrowd(t, "automatic", nil)
	if c.s.TakeOver(bg, c.dead(c.movie()), stalledFinding) {
		t.Fatal("nobody holds the unit")
	}
}

func TestTheHintingPeerIsAskedFirst(t *testing.T) {
	c := newCrowd(t, "automatic", nil)
	c.join("aa", "automatic", domain.KindMovie).hold(movieKey, "", matrixRelease)
	c.peer.hold(movieKey, "", matrixRelease)
	m := c.movie()
	c.hint("ee", "bluray-1080p")
	c.s.AfterPoll(bg, []store.StoredDownload{c.dead(m)})
	if got := c.grabbedFrom(); len(got) != 1 || got[0] != "ee" {
		t.Fatalf("grabbed from %v, want the hinting peer ee", got)
	}
}

func TestAPeerHintingTwiceIsAskedOnce(t *testing.T) {
	c := newCrowd(t, "automatic", nil)
	c.join("aa", "automatic", domain.KindMovie).hold(movieKey, "", matrixRelease)
	m := c.movie()
	c.hint("ee", "bluray-1080p")
	c.hint("ee", "webdl-2160p")
	c.s.AfterPoll(bg, []store.StoredDownload{c.dead(m)})
	if got := c.grabbedFrom(); len(got) != 1 || got[0] != "aa" {
		t.Fatalf("grabbed from %v, want aa", got)
	}
	if c.peer.asks != 1 {
		t.Fatalf("the hinting peer was asked %d times", c.peer.asks)
	}
}

func TestPeersNotSharingTheKindAreNeverAsked(t *testing.T) {
	c := newCrowd(t, "automatic", nil)
	tvOnly := c.join("zz", "automatic", domain.KindTV)
	tvOnly.hold(movieKey, "", matrixRelease)
	m := c.movie()
	c.hint("zz", "bluray-1080p")
	c.s.AfterPoll(bg, []store.StoredDownload{c.dead(m)})
	if got := c.grabbedFrom(); len(got) != 0 || tvOnly.asks != 0 {
		t.Fatalf("grabbed from %v; the tv-only peer was asked %d times", got, tvOnly.asks)
	}
}

func TestAPeerWithAnUnusableWindowIsSkipped(t *testing.T) {
	c := newCrowd(t, "automatic", nil)
	p := c.cfg.Peers["ee"]
	p.Fallback.Window = "whenever"
	c.cfg.Peers["ee"] = p
	c.peer.hold(movieKey, "", matrixRelease)
	c.s.AfterPoll(bg, []store.StoredDownload{c.dead(c.movie())})
	if got := c.grabbedFrom(); len(got) != 0 {
		t.Fatalf("grabbed from %v through an unusable window", got)
	}
}

func TestAPeerListingNoFilesIsSkipped(t *testing.T) {
	c := newCrowd(t, "automatic", nil)
	c.peer.held[movieKey+"|"] = peerdl.Manifest{Item: movieKey, Release: matrixRelease, ETag: "e1"}
	c.s.AfterPoll(bg, []store.StoredDownload{c.dead(c.movie())})
	if got := c.grabbedFrom(); len(got) != 0 {
		t.Fatalf("grabbed from %v an empty copy", got)
	}
}

// grabRefuser accepts every release when deciding and refuses every grab.
type grabRefuser struct{ *hintSearcher }

func (grabRefuser) GrabHinted(context.Context, federation.Target, federation.HintedRelease) (federation.Decision, error) {
	return federation.Decision{Reasons: []string{"queue full"}}, nil
}

func TestARefusedGrabIsNoTakeOver(t *testing.T) {
	c := newCrowd(t, "automatic", func(d *federation.Deps) { d.Search = grabRefuser{d.Search.(*hintSearcher)} })
	c.peer.hold(movieKey, "", matrixRelease)
	if c.s.TakeOver(bg, c.dead(c.movie()), stalledFinding) {
		t.Fatal("a refused grab took over")
	}
	if !strings.Contains(c.logs.String(), "fetch from peer") {
		t.Fatalf("the refusal was not logged: %q", c.logs.String())
	}
}

// importOf reports an import of download id with status as event type typ.
func (fn *fallbackNode) importOf(typ domain.EventType, id int64, status domain.ImportStatus) {
	out := domain.ImportOutcome{DownloadID: id, Status: status}
	fn.s.OnQueueEvent(bg, domain.Event{Type: typ, Data: domain.ImportEventData{Outcome: out}})
}

// peerJob stores the peer transfer peer-1 replacing dead and queues its
// download under the given downloader.
func (fn *fallbackNode) peerJob(dead int64, downloader domain.ObjectKey, m domain.ItemRef) int64 {
	fn.t.Helper()
	if err := fn.st.PutTransfer(bg, store.FedTransfer{ClientID: "peer-1", ItemKey: movieKey, Peer: "ee", Category: "movies",
		Folder: "/x", State: "completed", Replaces: dead}); err != nil {
		fn.t.Fatal(err)
	}
	d := store.StoredDownload{Download: domain.Download{Downloader: downloader, DownloadID: "peer-1", Protocol: domain.ProtoPeer,
		Kind: domain.KindMovie, State: domain.StateImported, Links: []domain.DownloadLink{{Item: m, Status: domain.LinkImported}}}}
	return fn.q.Put(d, domain.Grab{Kind: domain.KindMovie, ItemRefs: []domain.ItemRef{m}})
}

func TestOnlyACompletedImportOfAPeerCopyRemovesTheDeadDownload(t *testing.T) {
	cases := map[string]func(fn *fallbackNode, m domain.ItemRef, dead int64){
		"failed import": func(fn *fallbackNode, m domain.ItemRef, dead int64) {
			fn.importOf(domain.EvImportCompleted, fn.peerJob(dead, federation.PeerDownloader, m), domain.ImportFailed)
		},
		"another event type": func(fn *fallbackNode, m domain.ItemRef, dead int64) {
			fn.importOf(domain.EvImportBlocked, fn.peerJob(dead, federation.PeerDownloader, m), domain.ImportImported)
		},
		"another client with the same id": func(fn *fallbackNode, m domain.ItemRef, dead int64) {
			fn.importOf(domain.EvImportCompleted, fn.peerJob(dead, "qbit", m), domain.ImportImported)
		},
		"a transfer replacing nothing": func(fn *fallbackNode, m domain.ItemRef, _ int64) {
			fn.importOf(domain.EvImportCompleted, fn.peerJob(0, federation.PeerDownloader, m), domain.ImportImported)
		},
	}
	for name, run := range cases {
		t.Run(name, func(t *testing.T) {
			fn := newFallbackNode(t, "automatic")
			m := fn.movie()
			run(fn, m, fn.dead(m).ID)
			if removed := fn.q.Removed(); len(removed) != 0 {
				t.Fatalf("removed %+v", removed)
			}
			if acts, _, _ := fn.rule.Actions(bg, 0, 10); len(acts) != 0 {
				t.Fatalf("rule actions %+v", acts)
			}
		})
	}
}

func TestAPeerImportWithoutQueueOrRulesIsIgnored(t *testing.T) {
	for name, drop := range map[string]func(d *federation.Deps){
		"no queue": func(d *federation.Deps) { d.Queue = nil },
		"no rules": func(d *federation.Deps) { d.Rules = nil },
	} {
		t.Run(name, func(t *testing.T) {
			fn := newFallbackNodeWith(t, config.PeerFallback{Stalled: "automatic"}, drop)
			m := fn.movie()
			fn.importOf(domain.EvImportCompleted, fn.peerJob(fn.dead(m).ID, federation.PeerDownloader, m), domain.ImportImported)
			if removed := fn.q.Removed(); len(removed) != 0 {
				t.Fatalf("removed %+v", removed)
			}
		})
	}
}

func TestThePeerFallbackRuleRechecksNothingItCannotFind(t *testing.T) {
	off := federation.PeerFallbackRule(func() *federation.Service { return nil })
	if ok, err := off.Recheck(bg, rules.Candidate{Key: "1"}); ok || err != nil {
		t.Fatalf("federation off: %v %v", ok, err)
	}
	fn := newFallbackNode(t, "automatic")
	on := federation.PeerFallbackRule(func() *federation.Service { return fn.s })
	for _, key := range []string{"not-a-number", "12345"} {
		if ok, err := on.Recheck(bg, rules.Candidate{Key: key}); ok || err == nil {
			t.Fatalf("candidate %q: %v %v", key, ok, err)
		}
	}
}
