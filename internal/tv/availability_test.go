// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package tv

import (
	"context"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
)

func availableFor(h *harness, id int64) int {
	n := 0
	for _, ev := range h.pub.of(domain.EvItemAvailable) {
		for _, it := range ev.Items {
			if it.Ref.ID == id {
				n++
			}
		}
	}
	return n
}

func episodeByCode(t *testing.T, h *harness, seriesID int64, code string) EpisodeView {
	t.Helper()
	d, err := h.svc.Detail(context.Background(), seriesID)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range d.Episodes {
		if e.Code() == code {
			return e
		}
	}
	t.Fatalf("no episode %s", code)
	return EpisodeView{}
}

func TestAnEpisodeMonitoredAgainIsAnnouncedAgain(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	s := h.add(t, "all")
	e := episodeByCode(t, h, s.ID, "S01E01")
	if _, err := h.svc.SetEpisodesMonitored(ctx, []int64{e.ID}, false); err != nil {
		t.Fatal(err)
	}
	if _, err := h.svc.SetEpisodesMonitored(ctx, []int64{e.ID}, true); err != nil {
		t.Fatal(err)
	}
	if n := availableFor(h, e.ID); n != 1 {
		t.Fatalf("an episode taken off and put back is announced %d times", n)
	}
}

func TestMonitoringAnAlreadyAnnouncedEpisodeDoesNotAnnounceItAgain(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	s, _, err := h.svc.Add(ctx, AddRequest{TMDBID: 77, Monitor: "none"})
	if err != nil {
		t.Fatal(err)
	}
	e := episodeByCode(t, h, s.ID, "S01E01")
	if _, err := h.svc.SetEpisodesMonitored(ctx, []int64{e.ID}, true); err != nil {
		t.Fatal(err)
	}
	if n := availableFor(h, e.ID); n != 0 {
		t.Fatalf("an episode that aired before it was added is announced %d times", n)
	}
}

func TestMonitoringWhatIsAlreadyMonitoredPublishesNothing(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	s := h.add(t, "all")
	e := episodeByCode(t, h, s.ID, "S01E01")
	before := len(h.pub.of(domain.EvItemUpdated))
	if n, err := h.svc.SetEpisodesMonitored(ctx, []int64{e.ID}, true); err != nil || n != 0 {
		t.Fatalf("%d %v", n, err)
	}
	if got := len(h.pub.of(domain.EvItemUpdated)); got != before {
		t.Fatalf("a change that changed nothing published %d events", got-before)
	}
}

func TestAMonitoringChangeNamesExactlyTheEpisodesItChanged(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	s := h.add(t, "all")
	a, b := episodeByCode(t, h, s.ID, "S01E01"), episodeByCode(t, h, s.ID, "S01E02")
	if _, err := h.svc.SetEpisodesMonitored(ctx, []int64{a.ID, b.ID}, false); err != nil {
		t.Fatal(err)
	}
	evs := h.pub.of(domain.EvItemUpdated)
	items := evs[len(evs)-1].Items
	if len(items) != 2 || items[0].Ref.ID != a.ID || items[1].Ref.ID != b.ID {
		t.Fatalf("%+v", items)
	}
}

func TestTheNextAiringIsTheEarliestFutureEpisode(t *testing.T) {
	h := newHarness(t)
	h.add(t, "all")
	next, err := h.svc.CheckAvailability(context.Background())
	if err != nil || next.Before(*at(5)) || !next.Before(*at(6)) {
		t.Fatalf("next airing %v %v", next, err)
	}
}

func TestAnAnnouncedEpisodeIsMonitored(t *testing.T) {
	h := newHarness(t)
	h.add(t, "all")
	h.clock.Lock()
	h.now = day0.AddDate(0, 0, 6)
	h.clock.Unlock()
	if _, err := h.svc.CheckAvailability(context.Background()); err != nil {
		t.Fatal(err)
	}
	av := h.pub.of(domain.EvItemAvailable)
	if len(av) != 1 || !av[0].Data.(domain.ItemEventData).Monitored {
		t.Fatalf("%+v", av)
	}
}
