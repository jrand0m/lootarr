// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package importer

import (
	"cmp"
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/jrand0m/lootarr/internal/domain"
)

// Outcomes of purging one recycled file.
const (
	PurgePurged       = "purged"
	PurgeAlreadyGone  = "already-gone" // nothing left on disk: closed as purged
	PurgeUnavailable  = "unavailable"
	PurgeKindInactive = "kind-inactive"
	PurgeNotFound     = "not-found"
	PurgeFailed       = "failed"
)

// MaxBatch is the most entries one recycle or unmapped action takes.
const MaxBatch = 100

// ErrBatch refuses an empty or too large batch.
var ErrBatch = errors.New("pick between 1 and 100 entries")

// PurgeResult is what purging one recycled file did.
type PurgeResult struct {
	ID      int64  `json:"id"`
	Outcome string `json:"outcome"`
	Size    int64  `json:"size"`
	Message string `json:"message,omitempty"`
}

// Purge deletes the chosen recycled files for good, the owner's own action,
// so it works whatever the automatic purge's mode. Each file deleted or
// already gone is closed as purged, logged and recorded in history.
func (s *Service) Purge(ctx context.Context, ids []int64, actor string) ([]PurgeResult, error) {
	if len(ids) == 0 || len(ids) > MaxBatch {
		return nil, ErrBatch
	}
	out := make([]PurgeResult, len(ids))
	for i, id := range ids {
		out[i] = s.purgeOne(ctx, id, cmp.Or(actor, "user"))
	}
	return out, nil
}

func (s *Service) purgeOne(ctx context.Context, id int64, actor string) PurgeResult {
	a, m, err := s.recycleAction(ctx, id)
	switch {
	case err != nil || a.Status != "acted":
		return PurgeResult{ID: id, Outcome: PurgeNotFound}
	case !s.reachable(m.To):
		return PurgeResult{ID: id, Outcome: PurgeUnavailable}
	case !s.d.Modes.Active(actionKind(a, m)):
		return PurgeResult{ID: id, Outcome: PurgeKindInactive}
	}
	r := PurgeResult{ID: id, Outcome: PurgeAlreadyGone}
	if fi, err := os.Lstat(m.To); err == nil {
		if err := os.RemoveAll(filepath.Dir(m.To)); err != nil { // the file's own entry folder
			return PurgeResult{ID: id, Outcome: PurgeFailed, Message: err.Error()}
		}
		r.Outcome, r.Size = PurgePurged, fi.Size()
	}
	if err := s.d.Rules.MarkPurged(ctx, id); err != nil {
		return PurgeResult{ID: id, Outcome: PurgeFailed, Message: err.Error()}
	}
	s.publishAs(actor, domain.EvFileDeleted, recycledItems(a, m, func(refs []domain.ItemRef) []domain.EventItem { return s.titles(ctx, refs) }),
		domain.FileEventData{Path: m.From, RecyclePath: m.To, Reason: "purged"})
	s.d.Log.Info("recycled file purged", "path", m.To, "from", m.From, "outcome", r.Outcome, "size", r.Size, "actor", actor)
	return r
}
