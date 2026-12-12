// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package queue

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
)

// ErrTracked refuses a client download one of lootarr's live downloads
// holds: removing it goes through the queue's removal, and adopting it is an
// assign from the queue.
var ErrTracked = errors.New("lootarr already tracks this download: remove or assign it from the queue")

// Disposer decides what a removal with files may delete.
type Disposer interface {
	// Prepare is asked before the client is told to remove a download with
	// its files. handled=false keeps the client deleting every file.
	// handled=true: the client deletes the files itself only when
	// clientDeletes; otherwise the torrent goes without its files and Finish
	// deletes what may go. It runs while the queue is locked: it must not
	// call back into the queue.
	Prepare(ctx context.Context, d store.StoredDownload, by domain.Actor) (handled, clientDeletes bool, err error)
	// Finish runs after the client let go of a handled download; it answers
	// the files deleted and kept.
	Finish(ctx context.Context, d store.StoredDownload) (removed, kept int, err error)
}

// TorrentRef is a download's torrent record as its detail names it.
type TorrentRef struct {
	ID              int64 `json:"id"`
	MagnetAvailable bool  `json:"magnetAvailable"`
	Private         bool  `json:"private"`
	Removal         any   `json:"removal,omitempty"`
}

// RemoveUntracked removes a torrent lootarr did not grab from a client, with
// its files when asked. It is refused (ErrTracked) while a live download of
// that client holds the hash, and recorded instead of sent while any media
// kind is in shadow mode (the torrent belongs to no kind, as a client-wide
// write). A torrent the client no longer has is already removed. It
// publishes nothing: the caller reports the removal.
func (s *Service) RemoveUntracked(ctx context.Context, client domain.ObjectKey, clientID string, deleteFiles bool) error {
	c, err := s.clientInfo(client)
	if err != nil {
		return err
	}
	s.mu.Lock() // no grab of the same hash between the check and the removal
	defer s.mu.Unlock()
	if err := s.untracked(ctx, client, clientID); err != nil {
		return err
	}
	if err := s.shadowed(client, "remove-untracked", map[string]any{"id": clientID, "deleteFiles": deleteFiles}); err != nil {
		return err
	}
	if err := c.Impl.Remove(ctx, clientID, deleteFiles); !errors.Is(err, plugin.ErrNotFound) {
		return err
	}
	return nil
}

// untracked refuses a client id one of lootarr's live downloads of that
// client holds; ids are compared without case, as the poll does.
func (s *Service) untracked(ctx context.Context, client domain.ObjectKey, clientID string) error {
	live, err := s.d.Repo.Downloads(ctx, liveStates...)
	if err != nil {
		return err
	}
	for _, d := range live {
		if d.Downloader == client && strings.EqualFold(d.DownloadID, clientID) {
			return fmt.Errorf("%w (download %d)", ErrTracked, d.ID)
		}
	}
	return nil
}
