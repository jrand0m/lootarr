// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package librarian

import (
	"context"

	"github.com/jrand0m/lootarr/internal/domain"
)

// IgnoreResult is one entry's ignored flag after the call.
type IgnoreResult struct {
	ID      int64 `json:"id"`
	Ignored bool  `json:"ignored"`
}

// SetIgnored hides entries from the list, or lists them again. Each change
// is logged and announced; an entry already in that state is answered
// without a change, an unknown id is left out of the results.
func (s *Service) SetIgnored(ctx context.Context, ids []int64, ignored bool, actor string) ([]IgnoreResult, error) {
	if len(ids) == 0 || len(ids) > MaxBatch {
		return nil, ErrBatch
	}
	out := make([]IgnoreResult, 0, len(ids))
	for _, id := range ids {
		e, ok, err := s.d.Entries.Get(ctx, id)
		if err != nil {
			return out, err
		}
		if !ok {
			continue
		}
		if e.Ignored != ignored {
			if err := s.write(func() error { return s.d.Entries.SetIgnored(ctx, id, ignored) }); err != nil {
				return out, err
			}
			s.announceIgnored(e, ignored, actor)
		}
		out = append(out, IgnoreResult{ID: id, Ignored: ignored})
	}
	return out, nil
}

func (s *Service) announceIgnored(e domain.UnmappedEntry, ignored bool, actor string) {
	msg := "unmapped file ignored"
	if !ignored {
		msg = "unmapped file listed again"
	}
	s.d.Log.Info(msg, "path", e.Path)
	s.publish(domain.EvUnmappedIgnored, actor, nil, domain.UnmappedEventData{Path: e.Path, Root: e.Root, Ignored: &ignored})
}
