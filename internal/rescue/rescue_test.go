// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rescue

import (
	"reflect"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/rotation"
)

func TestEligible(t *testing.T) {
	ok := domain.Download{Protocol: domain.ProtoTorrent, Kind: domain.KindMovie, State: domain.StateQueued}
	if yes, why := Eligible(ok, domain.ModeActive); !yes || why != "" {
		t.Fatalf("a queued movie torrent: %v %q", yes, why)
	}
	for _, st := range []domain.DownloadState{domain.StateDownloading, domain.StateStalled} {
		d := ok
		d.State = st
		if yes, _ := Eligible(d, domain.ModeActive); !yes {
			t.Errorf("%s is unfinished", st)
		}
	}
	cases := map[string]func(*domain.Download, *domain.KindMode){
		NotTorrent:    func(d *domain.Download, _ *domain.KindMode) { d.Protocol = domain.ProtoUsenet },
		NotKind:       func(d *domain.Download, _ *domain.KindMode) { d.Kind = domain.KindBook },
		NotHeld:       func(d *domain.Download, _ *domain.KindMode) { d.Held = true },
		NotUnfinished: func(d *domain.Download, _ *domain.KindMode) { d.State = domain.StateCompleted },
		NotActive:     func(_ *domain.Download, m *domain.KindMode) { *m = domain.ModeShadow },
	}
	for want, change := range cases {
		d, mode := ok, domain.ModeActive
		change(&d, &mode)
		if yes, why := Eligible(d, mode); yes || why != want {
			t.Errorf("%s: %v %q", want, yes, why)
		}
	}
}

func TestEnterAndSwitchRestartTheClock(t *testing.T) {
	p := Priority{Step: StepPinned, Waiting: true, Clock: Clock{Run: time.Hour, NoSeeds: time.Hour, Idle: time.Hour, IdleNoted: true,
		Measure: rotation.Record{LastSeen: t0}, Scrape: Scrape{OK: true, Seeders: 3}},
		Tried: []string{"aa"}, Pending: &Pending{ReleaseID: "r"}}
	e := p.Enter(StepMoreSeeders, t0)
	if e.Step != StepMoreSeeders || !e.StepAt.Equal(t0) || e.Waiting || e.Clock.Run != 0 || e.Clock.Scrape.Seeders != 3 ||
		e.Clock.NoSeeds != 0 || e.Clock.Idle != 0 || e.Clock.IdleNoted || !e.Clock.Measure.LastSeen.Equal(t0) {
		t.Fatalf("enter %+v", e)
	}
	s := e.Switch(9, "New", Level{Name: "1080p", Rank: 3}, "bb", t0.Add(time.Minute))
	if s.DownloadID != 9 || s.Title != "New" || s.Level.Name != "1080p" || s.Step != StepMoreSeeders ||
		s.Clock != (Clock{}) || s.Pending != nil || len(s.Tried) != 2 || s.Tried[1] != "bb" || !s.StepAt.Equal(t0.Add(time.Minute)) {
		t.Fatalf("switch %+v", s)
	}
	if direct := p.Switch(9, "New", s.Level, "", t0); direct.Waiting {
		t.Fatal("a switch stops the wait")
	}
	if again := s.Switch(9, "New", s.Level, "bb", t0); len(again.Tried) != 2 {
		t.Fatalf("tried once: %v", again.Tried)
	}
	if again := s.Switch(9, "New", s.Level, "", t0); len(again.Tried) != 2 {
		t.Fatalf("no key, nothing tried: %v", again.Tried)
	}
}

func TestListExpires(t *testing.T) {
	p := Priority{Step: StepListed, ListedAt: t0}
	if p.ListExpired(t0.Add(ListExpiry - time.Second)) {
		t.Fatal("too soon")
	}
	if !p.ListExpired(t0.Add(ListExpiry)) {
		t.Fatal("after 7 days")
	}
	if (Priority{Step: StepListed}).ListExpired(t0.Add(30 * ListExpiry)) {
		t.Fatal("a list not shown does not expire")
	}
	if (Priority{Step: StepAsked, ListedAt: t0}).ListExpired(t0.Add(ListExpiry)) {
		t.Fatal("only a listed priority expires")
	}
}

func TestWiderUnit(t *testing.T) {
	ep := Unit{Kind: domain.KindTV, SeriesID: 4, Season: 2, EpisodeID: 40}
	if w, ok := ep.Wider(); !ok || !reflect.DeepEqual(w, Unit{Kind: domain.KindTV, SeriesID: 4, Season: 2}) {
		t.Fatalf("episode → season: %+v %v", w, ok)
	}
	for _, u := range []Unit{{Kind: domain.KindTV, SeriesID: 4, Season: 2}, {Kind: domain.KindMovie, MovieID: 1}, {Kind: domain.KindMusic, AlbumID: 3}} {
		if _, ok := u.Wider(); ok {
			t.Errorf("%+v has no wider unit", u)
		}
	}
}
