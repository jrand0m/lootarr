// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package books

import (
	"context"

	"github.com/jrand0m/lootarr/internal/domain"
)

// CheckReleased publishes item.available once for each monitored, wanted
// unit whose work's publish date has passed, and records it. A work without
// a date is never announced (it is searched from the backlog instead).
// Shadow mode records availability the same way; automation decides what
// a shadowed search may do.
func (s *Service) CheckReleased(ctx context.Context) error {
	var due []domain.BookUnit
	if err := s.d.Repo.PendingAvailability(ctx, s.d.Now(), func(u domain.BookUnit) error {
		due = append(due, u)
		return nil
	}); err != nil {
		return err
	}
	var done []int64
	for _, u := range due {
		v, err := found(s.d.Repo.UnitView(ctx, u.ID))
		if err != nil {
			s.logErr("read released unit", err, "unit", u.ID)
			continue
		}
		s.d.Log.Info("books: work released", "author", v.Author.Name, "work", v.Work.Title, "format", u.Format)
		s.publish(ctx, domain.EvItemAvailable, "system", []domain.EventItem{UnitItem(v.Author, v.Work, v.Unit)},
			domain.ItemEventData{Reason: "released", Monitored: true})
		done = append(done, u.ID)
	}
	return s.d.Repo.MarkAvailable(ctx, done)
}
