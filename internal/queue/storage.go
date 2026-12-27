// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package queue

import (
	"context"
	"slices"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
)

// Storage tells the queue whether the folders its downloads need are there.
type Storage interface {
	// Away is the reason a kind or a path waits, nil when its storage is there.
	Away(kind domain.MediaKind, paths ...string) error
	// Confirm is Away after a fresh look.
	Confirm(ctx context.Context, kind domain.MediaKind, paths ...string) error
	// Release forgets that lootarr paused these downloads of a client; none
	// named = all of them.
	Release(ctx context.Context, client domain.ObjectKey, ids ...string)
}

// alwaysThere is the storage nobody watches.
type alwaysThere struct{}

func (alwaysThere) Away(domain.MediaKind, ...string) error                     { return nil }
func (alwaysThere) Confirm(context.Context, domain.MediaKind, ...string) error { return nil }
func (alwaysThere) Release(context.Context, domain.ObjectKey, ...string)       {}

// away is the reason a download waits for its storage; nil = it does not.
func (s *Service) away(d store.StoredDownload) error {
	return s.d.Storage.Away(d.Kind, d.SavePath, d.ContentPath)
}

// waits: a download whose storage is away keeps its state whatever the
// client says about it. A client that lost a download, or reports it failed,
// is believed only after a fresh look at the storage: such news is often the
// first sign of an outage.
func (s *Service) waits(ctx context.Context, d store.StoredDownload, snap plugin.Snapshot, listed bool) error {
	news := !listed || snap.State == domain.StateFailed && d.State != domain.StateFailed
	if err := s.away(d); err != nil || !news {
		return err
	}
	return s.d.Storage.Confirm(ctx, d.Kind, d.SavePath, d.ContentPath)
}

// wait follows the progress of a waiting download and says why it waits; it
// reports whether the progress moved.
func (s *Service) wait(ctx context.Context, d *store.StoredDownload, snap plugin.Snapshot, listed bool, why error) bool {
	moved := listed && copySnapshot(d, snap)
	if slices.Contains(activeStates, d.State) {
		d.StatusReason = why.Error()
	}
	s.warn("save a waiting download", s.d.Repo.Save(ctx, *d), "download", d.ID)
	return moved
}
