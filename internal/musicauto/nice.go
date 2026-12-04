package musicauto

import (
	"context"
	"slices"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/nice"
)

// niceSettings are the nice-indexing settings; off when none are wired.
func (s *Service) niceSettings() nice.Settings {
	if s.d.Nice == nil {
		return nice.Settings{}
	}
	return s.d.Nice()
}

// StartBundles lets monitoring bundles run with ctx.
func (s *Service) StartBundles(ctx context.Context) { s.bundles.Start(ctx) }

// WaitBundles blocks until no bundle runs (shutdown and tests).
func (s *Service) WaitBundles() { s.bundles.Wait() }

// monitoringChanged reports a user's monitoring change of artists or albums.
func monitoringChanged(ev domain.Event, data domain.ItemEventData) bool {
	return ev.Type == domain.EvItemUpdated && ev.Actor == "user" &&
		(slices.Contains(data.Changed, "monitored") || slices.Contains(data.Changed, "monitoring"))
}

// onMonitor bundles, per artist, the albums the user's monitoring change made
// wanted, and takes unmonitored albums out of pending bundles.
func (s *Service) onMonitor(ev domain.Event, data domain.ItemEventData, r refs) {
	if !monitoringChanged(ev, data) || !s.niceSettings().Enabled {
		return
	}
	if !data.Monitored {
		s.bundles.Remove(r.albums...)
		for _, id := range r.artists {
			s.bundles.Drop(id)
		}
		return
	}
	for _, id := range r.artists {
		s.bundles.Add(id, s.index.OfArtist(id)...)
	}
	for _, id := range r.albums {
		if e, ok := s.index.Wanted(id); ok {
			s.bundles.Add(e.Artist.ID, id)
		}
	}
}

// runBundle searches an artist's bundled albums one by one and reports what
// it cost.
func (s *Service) runBundle(ctx context.Context, artistID int64, ids []int64) {
	ids = slices.DeleteFunc(slices.Clone(ids), func(id int64) bool { _, ok := s.index.Wanted(id); return !ok })
	if len(ids) == 0 || s.searchable() != nil {
		return
	}
	ctx, rep := nice.WithReport(ctx)
	sum := s.searchWanted(ctx, ids)
	data := nice.BundleData(len(ids), nil, sum.Searches, len(s.d.Indexers()), rep.Counts())
	s.d.Log.Info("bundled search", "artist", artistID, "albums", data.Items, "searches", data.Searches,
		"sent", data.Sent, "stored", data.Stored, "withoutStored", data.WithoutStored)
	item := domain.EventItem{Ref: domain.ItemRef{Kind: domain.KindMusic, Variant: domain.VariantArtist, ID: artistID}}
	if ar, err := s.d.Music.Artist(ctx, artistID); err == nil {
		item = ar.EventItem()
	}
	s.publish(domain.EvSearchBundled, "automation", []domain.EventItem{item}, data)
}
