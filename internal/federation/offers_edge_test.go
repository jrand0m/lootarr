// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation_test

import (
	"errors"
	"testing"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation"
	"github.com/jrand0m/lootarr/internal/federation/peerdl"
	"github.com/jrand0m/lootarr/internal/store"
)

func TestOnlyASearchThatFoundNothingForItemsLeadsToAnOffer(t *testing.T) {
	o := newOfferNode(t, "manual")
	m := o.movie()
	o.peer.hold(movieKey, "", matrixRelease)
	o.misses.set(m, 5)
	for name, ev := range map[string]domain.Event{
		"other data": {Type: domain.EvSearchCompleted, Kind: m.Kind, Items: []domain.EventItem{{Ref: m}}},
		"no items":   {Type: domain.EvSearchCompleted, Kind: m.Kind, Data: domain.SearchEventData{Origin: domain.OriginAutomatic}},
	} {
		o.s.OnQueueEvent(bg, ev)
		o.s.Settle()
		if got := o.offers(); len(got) != 0 {
			t.Fatalf("%s: offers %v", name, got)
		}
	}
}

func TestANodeWithoutSearchStatesMakesNoOffer(t *testing.T) {
	fn := newFallbackNodeWith(t, config.PeerFallback{NotFound: "manual"}, func(d *federation.Deps) { d.Searches = nil })
	o := &offerNode{fallbackNode: fn}
	m := o.movie()
	o.peer.hold(movieKey, "", matrixRelease)
	o.searched(m, "")
	if got := o.offers(); len(got) != 0 {
		t.Fatalf("offers %v", got)
	}
}

func TestOneMissIsEnoughWhenNoMinimumIsSet(t *testing.T) {
	misses := &missCounts{n: map[domain.ItemRef]int{}}
	fn := newFallbackNodeWith(t, config.PeerFallback{NotFound: "manual"}, func(d *federation.Deps) { d.Searches = misses })
	o := &offerNode{fallbackNode: fn, misses: misses}
	m := o.movie()
	o.peer.hold(movieKey, "", matrixRelease)
	o.searched(m, "")
	if got := o.offers(); len(got) != 0 {
		t.Fatalf("offered before any miss: %v", got)
	}
	o.misses.set(m, 1)
	o.searched(m, "")
	if got := o.offers(); len(got) != 1 {
		t.Fatalf("offers after one miss %v", got)
	}
}

func TestAnOfferIsAcceptedOnlyFromItsPeer(t *testing.T) {
	o := newOfferNode(t, "manual")
	o.cfg.Peers["ff"] = config.FederationPeer{ID: "ff", Name: "FF", URL: "https://ff.example", Token: config.NewSecret("t"),
		Kinds: []domain.MediaKind{domain.KindMovie}}
	m := o.movie()
	o.peer.hold(movieKey, "", matrixRelease) // ee and ff answer alike
	o.misses.set(m, 3)
	o.searched(m, "")
	if err := o.s.AcceptOffer(bg, movieKey, "", "ff"); !errors.Is(err, federation.ErrNoOffer) {
		t.Fatalf("accepted ee's offer from ff: %v", err)
	}
	if _, grabbed, _ := o.f.snapshot(); len(grabbed) != 0 {
		t.Fatalf("grabbed %+v", grabbed)
	}
	if err := o.s.AcceptOffer(bg, movieKey, "", "ee"); err != nil {
		t.Fatal(err)
	}
	_, grabbed, _ := o.f.snapshot()
	if len(grabbed) != 1 || grabbed[0].Replaces != 0 || grabbed[0].Payload.URL != peerdl.PeerURL("ee", movieKey, "", 0) {
		t.Fatalf("grabbed %+v", grabbed)
	}
}

func TestAnOfferForAnItemNotInThisLibraryIsRefused(t *testing.T) {
	o := newOfferNode(t, "manual")
	const other = "movie:tmdb:604"
	o.peer.hold(other, "", "Other.Movie.1080p")
	if err := o.st.PutOffer(bg, store.FedOffer{ItemKey: other, Peer: "ee", Reason: "not-found", CreatedAt: o.clock.Now()}); err != nil {
		t.Fatal(err)
	}
	if err := o.s.AcceptOffer(bg, other, "", "ee"); !errors.Is(err, federation.ErrNoOffer) {
		t.Fatalf("err %v", err)
	}
	if _, grabbed, _ := o.f.snapshot(); len(grabbed) != 0 || o.peer.asks != 0 {
		t.Fatalf("grabbed %+v, asked the peer %d times", grabbed, o.peer.asks)
	}
}
