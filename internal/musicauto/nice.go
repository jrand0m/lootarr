package musicauto

import (
	"context"
	"slices"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/nice"
)

// StartBundles lets monitoring bundles run with ctx.
func (s *Service) StartBundles(ctx context.Context) { s.bundles.Start(ctx, s.runBundle) }

// WaitBundles blocks until no bundle runs (shutdown and tests).
func (s *Service) WaitBundles() { s.bundles.Wait() }

// runBundle searches an artist's bundled albums one by one and reports what
// it cost.
func (s *Service) runBundle(ctx context.Context, artistID int64, ids []int64) {
	ids = slices.DeleteFunc(slices.Clone(ids), func(id int64) bool { _, ok := s.index.Wanted(id); return !ok })
	ar, err := s.d.Music.Artist(ctx, artistID)
	if err != nil || len(ids) == 0 || s.searchable() != nil {
		return
	}
	ctx, rep := nice.WithReport(ctx)
	sum := s.searchWanted(ctx, ids)
	data := nice.BundleData(len(ids), nil, sum.Searches, len(s.d.Indexers()), rep.Counts())
	s.d.Log.Info("bundled search", "artist", ar.Name, "albums", data.Items, "searches", data.Searches,
		"sent", data.Sent, "stored", data.Stored, "withoutStored", data.WithoutStored)
	s.publish(domain.EvSearchBundled, "automation", []domain.EventItem{ar.EventItem()}, data)
}
