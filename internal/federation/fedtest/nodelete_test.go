// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package fedtest_test

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/federation/fedtest"
	"github.com/jrand0m/lootarr/internal/movies"
	"github.com/jrand0m/lootarr/internal/music"
)

// schedule is one random run over the owner's three-node layout: users
// add, edit and delete, links are cut and healed, nodes restart.
type schedule struct {
	t     *testing.T
	h     *fedtest.Harness
	r     *rand.Rand
	nodes []string
}

var films = []int64{11, 12, 13}

func (s *schedule) node() *fedtest.Node { return s.h.N(s.nodes[s.r.IntN(len(s.nodes))]) }

// holdings is what each node's library holds: "<node> movie <tmdb>" and
// "<node> artist".
func (s *schedule) holdings() map[string]bool {
	out := map[string]bool{}
	for _, id := range s.nodes {
		n := s.h.N(id)
		for _, f := range films {
			if _, ok := n.Lib.Movies().ByTMDB(f); ok {
				out[fmt.Sprintf("%s movie %d", id, f)] = true
			}
		}
		if _, ok := n.Lib.Music().ByMBID(artist); ok {
			out[id+" artist"] = true
		}
	}
	return out
}

// step runs one random action and returns what a user deleted ("" when
// nothing).
func (s *schedule) step() string {
	n := s.node()
	f := films[s.r.IntN(len(films))]
	switch s.r.IntN(7) {
	case 0:
		_, _, _ = n.Lib.Movies().Add(bg, movies.AddRequest{TMDBID: f})
	case 1:
		_, _, _ = n.Lib.Music().Add(bg, music.AddRequest{MBID: artist})
	case 2:
		if m, ok := n.Lib.Movies().ByTMDB(f); ok {
			n.Lib.Movies().Delete(bg, m.ID)
			return fmt.Sprintf("%s movie %d", n.ID, f)
		}
	case 3:
		if m, ok := n.Lib.Movies().ByTMDB(f); ok {
			on := !m.Monitored
			_, _ = n.Lib.Movies().Update(bg, m.ID, movies.Patch{Monitored: &on})
		}
	case 4:
		albumOn(s.t, n, albumA, s.r.IntN(2) == 0)
	case 5:
		a, b := s.nodes[s.r.IntN(3)], s.nodes[s.r.IntN(3)]
		if a != b {
			s.h.Partition(a, b, s.r.IntN(2) == 0)
		}
	case 6:
		s.h.Restart(n.ID)
	}
	s.h.Advance(time.Duration(1+s.r.IntN(400)) * time.Second)
	return ""
}

// vanished lists what left a library without a user deleting it.
func vanished(before, after map[string]bool, deleted string) []string {
	var out []string
	for k := range before {
		if !after[k] && k != deleted {
			out = append(out, k)
		}
	}
	return out
}

func federationWrites(n *fedtest.Node) []string {
	var out []string
	for _, c := range n.Lib.Calls() {
		if c.Origin == "federation" {
			out = append(out, c.Op)
		}
	}
	return out
}

func TestNoReplicatedOperationDeletesOrMovesAnything(t *testing.T) {
	runs := 24
	if testing.Short() || raceDetector {
		runs = 6
	}
	for seed := range runs {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			h := threeNodes(t)
			if seed%2 == 1 {
				h.Configure(func(c *config.Federation) { c.Mode = "grow-only" })
			}
			h.Start()
			s := &schedule{t: t, h: h, r: rand.New(rand.NewPCG(uint64(seed), 7)), nodes: []string{"a", "b", "c"}}
			for range 30 {
				before := s.holdings()
				deleted := s.step()
				if gone := vanished(before, s.holdings(), deleted); len(gone) > 0 {
					t.Fatalf("left a library without a user deleting it: %v", gone)
				}
			}
			for _, id := range s.nodes {
				for _, op := range federationWrites(h.N(id)) {
					if strings.Contains(op, "delete") || strings.Contains(op, "rootFolder") {
						t.Fatalf("%s: the federation wrote %q", id, op)
					}
				}
			}
		})
	}
}
