// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation_test

import (
	"testing"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/movies"
)

func sharing(kinds ...domain.MediaKind) func(*config.Federation) {
	return func(c *config.Federation) {
		p := c.Peers["ee"]
		p.Kinds = kinds
		c.Peers["ee"] = p
	}
}

func TestAKindSharedLiveCapturesItsLibraryWithoutARestart(t *testing.T) {
	n := newNode(t, sharing(domain.KindMusic)).start()
	for _, id := range []int64{603, 604, 605} {
		_, _, _ = n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: id})
	}
	n.deliver()
	if len(n.own()) != 0 {
		t.Fatal("movies are not shared yet")
	}
	sharing(domain.KindMusic, domain.KindMovie)(&n.cfg)
	n.s.Reconfigured(bg)
	n.s.Settle()
	adds := 0
	for _, op := range opsOf(n.own()) {
		if op == "add movie:tmdb:603" || op == "add movie:tmdb:604" || op == "add movie:tmdb:605" {
			adds++
		}
	}
	if adds != 3 {
		t.Fatalf("want an add per movie, got %v", opsOf(n.own()))
	}
	before := len(n.own())
	n.s.Reconfigured(bg) // nothing new to share
	n.s.Settle()
	if len(n.own()) != before {
		t.Fatalf("captured again: %v", opsOf(n.own()[before:]))
	}
}

func TestRemovingAKindAndAddingItBackLogsNothingNew(t *testing.T) {
	n := newNode(t, sharing(domain.KindMovie)).start()
	_, _, _ = n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: 603})
	n.deliver()
	before := len(n.own())
	sharing(domain.KindMusic)(&n.cfg)
	n.s.Reconfigured(bg)
	n.s.Settle()
	sharing(domain.KindMusic, domain.KindMovie)(&n.cfg)
	n.s.Reconfigured(bg)
	n.s.Settle()
	if len(n.own()) != before {
		t.Fatalf("the reconcile scan is idempotent: %v", opsOf(n.own()[before:]))
	}
}
