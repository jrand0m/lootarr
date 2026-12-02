package tvauto

import (
	"context"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
)

// IDs lists the wanted episode ids.
func (x *Index) IDs() []int64 {
	x.mu.RLock()
	defer x.mu.RUnlock()
	out := make([]int64, 0, len(x.episodes))
	for id := range x.episodes {
		out = append(out, id)
	}
	return out
}

// Backlog searches the wanted episodes that are due, never searched first,
// then least recently searched, at most automation.BacklogBudget per run;
// several due episodes of one season are searched as that season.
func (s *Service) Backlog(ctx context.Context) error {
	if s.searchable() != nil || s.d.Searches == nil {
		return nil
	}
	due, err := automation.DueOf(ctx, s.d.Searches, domain.KindTV, s.index.IDs(), s.d.Now())
	s.searchWanted(ctx, due)
	return err
}
