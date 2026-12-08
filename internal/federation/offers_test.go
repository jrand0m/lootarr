// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation_test

import (
	"context"
	"sync"
	"testing"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation"
	"github.com/jrand0m/lootarr/internal/federation/peerdl"
)

// missCounts is the search state: searches in a row that grabbed nothing.
type missCounts struct {
	mu sync.Mutex
	n  map[domain.ItemRef]int
}

func (m *missCounts) State(_ context.Context, item domain.ItemRef) (domain.SearchState, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return domain.SearchState{Item: item, Misses: m.n[item]}, nil
}

func (m *missCounts) set(item domain.ItemRef, n int) { m.mu.Lock(); defer m.mu.Unlock(); m.n[item] = n }

type offerNode struct {
	*fallbackNode
	misses *missCounts
}

func newOfferNode(t *testing.T, notFound string) *offerNode {
	t.Helper()
	misses := &missCounts{n: map[domain.ItemRef]int{}}
	fn := newFallbackNodeWith(t, config.PeerFallback{Stalled: "off", NotFound: notFound, AfterMisses: 3},
		func(d *federation.Deps) { d.Searches = misses })
	return &offerNode{fallbackNode: fn, misses: misses}
}

// searched delivers a search.completed for item that grabbed grabbed.
func (o *offerNode) searched(item domain.ItemRef, grabbed string) {
	o.s.OnQueueEvent(bg, domain.Event{Type: domain.EvSearchCompleted, Kind: item.Kind, Items: []domain.EventItem{{Ref: item}},
		Data: domain.SearchEventData{Origin: domain.OriginAutomatic, Grabbed: grabbed}})
	o.s.Settle()
}

func (o *offerNode) offers() []string {
	rows, _ := o.st.Offers(bg, movieKey)
	var out []string
	for _, r := range rows {
		out = append(out, r.Peer+"/"+r.Reason)
	}
	return out
}

func TestNotFoundOffersAPeersCopyAfterEnoughMisses(t *testing.T) {
	o := newOfferNode(t, "manual")
	m := o.movie()
	o.peer.hold(movieKey, "", "The.Matrix.1999.1080p.BluRay")
	o.misses.set(m, 2)
	o.searched(m, "")
	if got := o.offers(); len(got) != 0 {
		t.Fatalf("offered after 2 misses: %v", got)
	}
	o.misses.set(m, 3)
	o.searched(m, "Some.Release")
	if got := o.offers(); len(got) != 0 {
		t.Fatalf("offered after a search that grabbed: %v", got)
	}
	o.searched(m, "")
	if got := o.offers(); len(got) != 1 || got[0] != "ee/not-found" {
		t.Fatalf("offers %v", got)
	}
	if _, grabbed, _ := o.f.snapshot(); len(grabbed) != 0 {
		t.Fatal("a manual policy grabbed")
	}
}

func TestNotFoundWithAutomaticPolicyFetches(t *testing.T) {
	o := newOfferNode(t, "automatic")
	m := o.movie()
	o.peer.hold(movieKey, "", "The.Matrix.1999.1080p.BluRay")
	o.misses.set(m, 5)
	o.searched(m, "")
	_, grabbed, _ := o.f.snapshot()
	if len(grabbed) != 1 || grabbed[0].Replaces != 0 || grabbed[0].Payload.URL != peerdl.PeerURL("ee", movieKey, "", 0) {
		t.Fatalf("grabbed %+v", grabbed)
	}
	if got := o.offers(); len(got) != 0 {
		t.Fatalf("offers %v", got)
	}
}

func TestNoOfferForACopyTheProfileRejects(t *testing.T) {
	o := newOfferNode(t, "manual")
	m := o.movie()
	o.peer.hold(movieKey, "", "Artist - Album (2021) [MP3 320]")
	o.f.reject["Artist - Album (2021) [MP3 320]"] = "lossless wanted"
	o.misses.set(m, 3)
	o.searched(m, "")
	if got := o.offers(); len(got) != 0 {
		t.Fatalf("offers %v", got)
	}
}

func TestAcceptingAnOfferStartsTheTransfer(t *testing.T) {
	o := newOfferNode(t, "manual")
	m := o.movie()
	o.peer.hold(movieKey, "", "The.Matrix.1999.1080p.BluRay")
	o.misses.set(m, 3)
	o.searched(m, "")
	if err := o.s.AcceptOffer(bg, movieKey, "", "ee"); err != nil {
		t.Fatal(err)
	}
	if _, grabbed, _ := o.f.snapshot(); len(grabbed) != 1 || grabbed[0].Payload.Kind != peerdl.PayloadKind {
		t.Fatalf("grabbed %+v", grabbed)
	}
	if got := o.offers(); len(got) != 0 {
		t.Fatalf("offer kept after it was accepted: %v", got)
	}
	if err := o.s.AcceptOffer(bg, movieKey, "", "ee"); err == nil {
		t.Fatal("accepted an offer that no longer exists")
	}
}

func TestAnOfferThePeerNoLongerHoldsIsKept(t *testing.T) {
	o := newOfferNode(t, "manual")
	m := o.movie()
	o.peer.hold(movieKey, "", "The.Matrix.1999.1080p.BluRay")
	o.misses.set(m, 3)
	o.searched(m, "")
	o.peer.mu.Lock()
	o.peer.held = map[string]peerdl.Manifest{}
	o.peer.mu.Unlock()
	if err := o.s.AcceptOffer(bg, movieKey, "", "ee"); err == nil {
		t.Fatal("accepted although the peer has no files")
	}
	if got := o.offers(); len(got) != 1 {
		t.Fatalf("offers %v", got)
	}
}
