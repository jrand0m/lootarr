// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package musicauto

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/nice"
)

// niceFixture wraps the indexer in the caching indexer and turns nice
// indexing on.
func niceFixture(t *testing.T) (*fixture, *nice.Settings) {
	t.Helper()
	f := newFixture(t)
	set := nice.Defaults()
	cached := nice.Indexer{Indexer: f.ix, Key: "ix", Store: &nice.Memory{}, Settings: func() nice.Settings { return set },
		Now: func() time.Time { return now }}
	f.svc.d.Indexers = func() []automation.Indexer { return []automation.Indexer{{Key: "ix", Impl: cached}} }
	f.svc.d.Nice = func() nice.Settings { return set }
	f.svc.bundles.Settings = f.svc.d.Nice
	return f, &set
}

// deliver feeds the recorded events from index from to the automation.
func (f *fixture) deliver(from int) int {
	f.pub.mu.Lock()
	evs := slices.Clone(f.pub.evs[from:])
	f.pub.mu.Unlock()
	for _, ev := range evs {
		f.svc.OnEvent(ctx, ev)
	}
	return from + len(evs)
}

func (f *fixture) monitor(t *testing.T, seen int, on bool, ids ...int64) int {
	t.Helper()
	if _, err := f.mus.SetAlbumsMonitored(ctx, ids, on); err != nil {
		t.Fatal(err)
	}
	return f.deliver(seen)
}

func TestAlbumMonitoringBundlesPerArtist(t *testing.T) {
	f, set := niceFixture(t)
	albums, _ := f.mus.Albums(ctx, f.artID)
	ids := []int64{albums[0].ID, albums[1].ID}
	seen := f.monitor(t, len(f.pub.evs), false, ids...)
	if p := f.svc.bundles.Pending(); len(p) != 0 {
		t.Fatalf("unmonitored albums bundled: %+v", p)
	}
	seen = f.monitor(t, seen, true, ids...)
	p := f.svc.bundles.Pending()
	if len(p) != 1 || p[0].Key != f.artID || !slices.Equal(p[0].Items, ids) || f.searches() != 0 {
		t.Fatalf("pending %+v, %d searches", p, f.searches())
	}
	seen = f.monitor(t, seen, false, ids[1])
	if p := f.svc.bundles.Pending(); len(p) != 1 || !slices.Equal(p[0].Items, ids[:1]) {
		t.Fatalf("pending after unmonitoring one %+v", p)
	}
	f.monitor(t, seen, true, ids[1])
	f.svc.bundles.Drop(f.artID)
	f.svc.runBundle(ctx, f.artID, ids)
	f.svc.runBundle(ctx, f.artID, ids) // a repeat: the queued grabs keep them wanted, the answers are stored
	if f.searches() != 2 || f.pub.count(domain.EvSearchBundled) != 2 {
		t.Fatalf("%d searches, %d events", f.searches(), f.pub.count(domain.EvSearchBundled))
	}
	var last domain.SearchBundledData
	ar, _ := f.mus.Artist(ctx, f.artID)
	for _, ev := range f.pub.evs {
		if ev.Type == domain.EvSearchBundled {
			last = ev.Data.(domain.SearchBundledData)
			if len(ev.Items) != 1 || ev.Items[0].Title != ar.Name {
				t.Errorf("bundle event names %+v", ev.Items)
			}
		}
	}
	if last.Items != 2 || last.Searches != 2 || last.Sent != 0 || last.Stored != 2 || last.WithoutStored != 2 || last.Seasons != nil {
		t.Errorf("bundle event %+v", last)
	}
	set.Enabled = false
	f.monitor(t, len(f.pub.evs), true, ids...)
	if p := f.svc.bundles.Pending(); len(p) != 0 {
		t.Errorf("off: pending %+v", p)
	}
}

func TestArtistMonitoringBundlesItsWantedAlbums(t *testing.T) {
	f, _ := niceFixture(t)
	ar, _ := f.mus.Artist(ctx, f.artID)
	on := domain.Event{Type: domain.EvItemUpdated, Actor: "user", Items: []domain.EventItem{ar.EventItem()},
		Data: domain.ItemEventData{Monitored: true, Changed: []string{"monitored"}}}
	f.svc.OnEvent(ctx, on)
	if p := f.svc.bundles.Pending(); len(p) != 1 || len(p[0].Items) != 2 {
		t.Fatalf("pending %+v", p)
	}
	off := on
	off.Data = domain.ItemEventData{Monitored: false, Changed: []string{"monitored"}}
	f.svc.OnEvent(ctx, off)
	if p := f.svc.bundles.Pending(); len(p) != 0 {
		t.Fatalf("pending %+v", p)
	}
	other := on
	other.Actor = "system"
	f.svc.OnEvent(ctx, other)
	if p := f.svc.bundles.Pending(); len(p) != 0 {
		t.Fatalf("a system change bundled %+v", p)
	}
}

func TestMusicBundleRunsInTheBackground(t *testing.T) {
	f, set := niceFixture(t)
	set.QuietFor = 10 * time.Millisecond
	f.svc.bundles.Now = time.Now
	c, cancel := context.WithCancel(ctx)
	defer cancel()
	f.svc.StartBundles(c)
	albums, _ := f.mus.Albums(ctx, f.artID)
	f.svc.bundles.Add(f.artID, albums[0].ID)
	f.svc.WaitBundles()
	f.svc.runBundle(ctx, f.artID, []int64{999})
	if f.searches() != 1 || f.pub.count(domain.EvSearchBundled) != 1 {
		t.Errorf("%d searches", f.searches())
	}
}

func TestMusicFailureResearchAsksAnew(t *testing.T) {
	f, _ := niceFixture(t)
	albums, _ := f.mus.Albums(ctx, f.artID)
	f.svc.runBundle(ctx, f.artID, []int64{albums[0].ID})
	asked := f.searches()
	ar, _ := f.mus.Artist(ctx, f.artID)
	f.svc.OnFailure(ctx, domain.Event{Type: domain.EvDownloadFailed, Items: []domain.EventItem{albums[0].EventItem(ar.Name)},
		Data: domain.DownloadEventData{Reason: "stalled"}})
	if f.searches() == asked {
		t.Error("the re-search was answered from kept results")
	}
}

func TestMusicBundleOfAGoneArtistRunsNothing(t *testing.T) {
	f, _ := niceFixture(t)
	albums, _ := f.mus.Albums(ctx, f.artID)
	f.svc.runBundle(ctx, 999, []int64{albums[0].ID})
	if f.searches() != 0 || f.pub.count(domain.EvSearchBundled) != 0 {
		t.Errorf("%d searches", f.searches())
	}
}

func TestMusicNewFillsDefaults(t *testing.T) {
	s := New(Deps{})
	if s.d.Now == nil || s.d.Log == nil {
		t.Fatalf("defaults %+v", s.d)
	}
	s.bundles.Settings = nice.Defaults
	s.bundles.Add(1, 2) // the bundler reads the clock
	l := slog.New(slog.NewTextHandler(io.Discard, nil))
	at := func() time.Time { return now }
	s = New(Deps{Log: l, Now: at})
	s.bundles.Add(1, 2)
	if s.d.Log != l || s.bundles.Pending()[0].First != now {
		t.Errorf("given values replaced: %+v", s.d)
	}
}
