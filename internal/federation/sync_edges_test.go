// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
)

type doerFunc func(*http.Request) (*http.Response, error)

func (f doerFunc) Do(r *http.Request) (*http.Response, error) { return f(r) }

func TestAPeerShowsAsSyncingDuringItsRound(t *testing.T) {
	var s *Service
	var during string
	s, _ = started(t, withPeer(nodeConfig("sa"), "ee", domain.KindMovie), func(d *Deps) {
		d.HTTP = func(string) Doer {
			return doerFunc(func(*http.Request) (*http.Response, error) {
				st, _ := s.Status(bg)
				during = peerOf(st, "ee").Status
				return nil, errors.New("offline")
			})
		}
	})
	_ = s.SyncAll(bg)
	if during != peerSyncing {
		t.Fatalf("status during the round %q", during)
	}
}

func addLocal(t *testing.T, s *Service, n int) {
	t.Helper()
	w := remoteWriter("sa", 1_700_000_000_000)
	ds := make([]crdt.Delta, n)
	for i := range ds {
		ds[i] = w.Add(mustKey(t, "movie:tmdb:"+strconv.Itoa(i+1)))
	}
	if _, err := s.mergeLocalForTest(ds...); err != nil {
		t.Fatal(err)
	}
}

func TestAPushWithNothingToSendLeavesThePeerAlone(t *testing.T) {
	for name, greet := range map[string]bool{"greeted": true, "never greeted": false} {
		t.Run(name, func(t *testing.T) {
			p := newFakePeer(t)
			s, d := syncedWith(t, p)
			if greet {
				greeted(t, d, "ee")
			}
			s.schedulePush()
			afterPushDelay(s, d)
			if got := d.Health.(*healthLog).of(eeRef); got != "" || p.requests() != "" {
				t.Fatalf("health %q requests %q", got, p.requests())
			}
		})
	}
}

func TestAPushReportsThePeerHealthy(t *testing.T) {
	for name, greet := range map[string]bool{"greeted": true, "never greeted": false} {
		t.Run(name, func(t *testing.T) {
			p := newFakePeer(t)
			s, d := syncedWith(t, p)
			if greet {
				greeted(t, d, "ee")
			}
			addLocal(t, s, 1)
			s.schedulePush()
			afterPushDelay(s, d)
			if got := d.Health.(*healthLog).of(eeRef); got != "ok" || p.pushedCount() != 1 {
				t.Fatalf("health %q pushed %d", got, p.pushedCount())
			}
		})
	}
}

func TestAFailedPushReportsThePeer(t *testing.T) {
	p := newFakePeer(t)
	p.fail = 1
	s, d := syncedWith(t, p)
	greeted(t, d, "ee")
	addLocal(t, s, 1)
	s.schedulePush()
	afterPushDelay(s, d)
	if got := d.Health.(*healthLog).of(eeRef); !strings.HasPrefix(got, "server_error: ") {
		t.Fatalf("health %q", got)
	}
}

func TestAPushLargerThanAPageGoesInPages(t *testing.T) {
	p := newFakePeer(t)
	s, d := syncedWith(t, p)
	greeted(t, d, "ee")
	addLocal(t, s, pageSize+1)
	s.schedulePush()
	afterPushDelay(s, d)
	if p.pushedCount() != pageSize+1 || p.requests() != "/federation/v1/deltas /federation/v1/deltas" {
		t.Fatalf("pushed %d with %s", p.pushedCount(), p.requests())
	}
}

// A peer that acknowledges only part of a short page is not sent the rest
// again in the same push.
func TestAShortPageIsSentOnce(t *testing.T) {
	var pushes atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pushes.Add(1)
		writeJSON(w, r, vectorBody{Vector: crdt.VersionVector{{Origin: "sa", Kind: domain.KindMovie}: 1}})
	}))
	t.Cleanup(srv.Close)
	cfg := withPeer(nodeConfig("sa"), "ee", domain.KindMovie)
	pe := cfg.Peers["ee"]
	pe.URL, pe.InsecureLan = srv.URL, true
	cfg.Peers["ee"] = pe
	s, d := started(t, cfg, func(d *Deps) { d.HTTP = func(string) Doer { return srv.Client() } })
	greeted(t, d, "ee")
	addLocal(t, s, 3)
	s.schedulePush()
	afterPushDelay(s, d)
	if n := pushes.Load(); n != 1 {
		t.Fatalf("%d pushes", n)
	}
}
