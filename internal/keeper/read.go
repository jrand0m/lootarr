// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package keeper

import (
	"context"

	"github.com/jrand0m/lootarr/internal/store"
)

// The archive as the API reads it: records outlive their torrents and go
// only when the owner forgets them.

// Archive pages the records, last seen first.
func (s *Service) Archive(ctx context.Context, f store.TorrentFilter, cursor string, limit int) ([]store.TorrentRecord, string, error) {
	return s.d.Torrents.Page(ctx, f, cursor, limit)
}

// Torrent returns one record, its magnet opened.
func (s *Service) Torrent(ctx context.Context, id int64) (store.TorrentRecord, error) {
	rec, ok, err := s.d.Torrents.Get(ctx, id)
	return rec, orNotFound(ok, err)
}

// TorrentOfDownload returns the torrent record a download grabbed.
func (s *Service) TorrentOfDownload(ctx context.Context, downloadID int64) (store.TorrentRecord, error) {
	rec, ok, err := s.d.Torrents.ByDownload(ctx, downloadID)
	return rec, orNotFound(ok, err)
}

// Metadata returns a record's stored .torrent bytes.
func (s *Service) Metadata(ctx context.Context, id int64) ([]byte, error) {
	b, ok, err := s.d.Torrents.Metadata(ctx, id)
	return b, orNotFound(ok, err)
}

// Forget drops a record with its metadata and offers; a torrent its client
// still lists, or one being removed, stays.
func (s *Service) Forget(ctx context.Context, id int64) error {
	rec, err := s.Torrent(ctx, id)
	switch {
	case err != nil:
		return err
	case rec.InClient || rec.Plan != nil:
		return ErrConflict
	}
	if err := s.d.Torrents.Forget(ctx, id); err != nil {
		return err
	}
	s.d.Log.Info("torrent forgotten", "torrent", rec.Name, "client", rec.Client)
	return nil
}

// ByHash lists the public records of a hash on every client; a private
// torrent never leaves this instance.
func (s *Service) ByHash(ctx context.Context, hash string) ([]store.TorrentRecord, error) {
	recs, err := s.d.Torrents.ByHash(ctx, hash)
	out := []store.TorrentRecord{}
	for _, r := range recs {
		if !r.Private {
			out = append(out, r)
		}
	}
	return out, err
}

// orNotFound is err, or ErrNotFound when nothing was found.
func orNotFound(ok bool, err error) error {
	if err == nil && !ok {
		return ErrNotFound
	}
	return err
}
