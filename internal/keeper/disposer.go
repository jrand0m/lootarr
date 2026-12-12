// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package keeper

import (
	"context"
	"strings"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/lifecycle"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/queue"
	"github.com/jrand0m/lootarr/internal/store"
)

// The keeper decides what the queue's removal of a download with its files
// may delete. The queue calls Prepare and Finish while it holds its lock:
// they read the store and the client, never the queue.

// reachedImport are the download states whose files may be in the library.
var reachedImport = map[domain.DownloadState]bool{domain.StateImported: true, domain.StateImportBlocked: true}

// Prepare is asked before the client removes a download with its files.
// A torrent with a removal in progress follows its plan. A user's removal of
// a download that reached the import is planned like a given-up torrent:
// every file goes except the library's own files and anything inside the
// library. Anything else is not handled and the client deletes every file.
func (s *Service) Prepare(ctx context.Context, d store.StoredDownload, by domain.Actor) (handled, clientDeletes bool, err error) {
	rec, ok, err := s.recordOf(ctx, d)
	if err != nil || !ok {
		return false, false, err
	}
	if rec.Plan != nil {
		p, err := decodePlan(rec.Plan)
		return err == nil, p.Mode == lifecycle.ModeClientDeletes, err
	}
	p, ok := s.planFor(ctx, rec, d, by)
	if !ok {
		return false, false, nil
	}
	return true, p.Mode == lifecycle.ModeClientDeletes, s.savePlan(ctx, rec.ID, p)
}

// Finish runs once the client let go of a handled download: it deletes the
// files the plan lets lootarr delete and answers the files deleted and kept
// (counted on the plan's own download only).
func (s *Service) Finish(ctx context.Context, d store.StoredDownload) (removed, kept int, err error) {
	rec, ok, err := s.recordOf(ctx, d)
	if err != nil || !ok || rec.Plan == nil {
		return 0, 0, err
	}
	p, err := decodePlan(rec.Plan)
	if err == nil {
		err = s.advance(ctx, rec, &p)
	}
	if err != nil || d.ID != p.Download {
		return 0, 0, err
	}
	return p.Removed, p.Kept + p.Failed, nil
}

// recordOf finds a download's torrent record: the one with a removal in
// progress, else the one in the client, else the latest.
func (s *Service) recordOf(ctx context.Context, d store.StoredDownload) (store.TorrentRecord, bool, error) {
	recs, err := s.d.Torrents.ByHash(ctx, d.DownloadID)
	var best store.TorrentRecord
	for _, r := range recs {
		if r.Client == string(d.Downloader) && rank(r) >= rank(best) {
			best = r
		}
	}
	return best, best.ID != 0, err
}

// rank orders the records of one hash for recordOf.
func rank(r store.TorrentRecord) int {
	switch {
	case r.ID == 0:
		return 0
	case r.Plan != nil:
		return 3
	case r.InClient:
		return 2
	}
	return 1
}

// planFor plans the removal with files of a download that reached the
// import, on a client that reports its torrents; false when it is not one
// or its files are not known.
func (s *Service) planFor(ctx context.Context, rec store.TorrentRecord, d store.StoredDownload, by domain.Actor) (RemovalPlan, bool) {
	c, ok := s.client(d.Downloader)
	if !reachedImport[d.State] || !ok || !archives(c) {
		return RemovalPlan{}, false
	}
	rec.Files = s.filesOf(ctx, c, rec)
	if len(rec.Files) == 0 {
		return RemovalPlan{}, false
	}
	files := s.identify(ctx, &pass{}, rec, []int64{d.ID}, checkStat)
	disp := lifecycle.Dispose(files, true, s.d.Roots(), rec.SavePath)
	who := byName(by)
	return newPlan(lifecycle.Decision{Cause: who, Reason: "removed with its files"}, disp, d.ID, who, s.d.Now()), true
}

// byName names who asked for a removal.
func byName(a domain.Actor) string {
	if a == domain.ActorUser {
		return ByUser
	}
	return ByAutomation
}

// filesOf are a record's files: the stored list, else what the client
// lists now.
func (s *Service) filesOf(ctx context.Context, c queue.Downloader, rec store.TorrentRecord) []lifecycle.File {
	if len(rec.Files) > 0 {
		return rec.Files
	}
	return s.clientFiles(ctx, c, rec.InfoHash)
}

// clientFiles are a torrent's files as its client lists them; none when it
// cannot list them.
func (s *Service) clientFiles(ctx context.Context, c queue.Downloader, id string) []lifecycle.File {
	lister, ok := plugin.As[plugin.FileLister](c.Impl)
	if !ok {
		return nil
	}
	entries, err := lister.Files(ctx, id)
	s.warn("list a torrent's files", err, "client", c.Key)
	out := make([]lifecycle.File, 0, len(entries))
	for _, e := range entries {
		out = append(out, lifecycle.File{Path: strings.TrimPrefix(e.Path, "/"), Size: e.Size})
	}
	return out
}

// archives reports a client that reports magnets and seeding phases.
func archives(c queue.Downloader) bool {
	_, ok := plugin.As[plugin.Archiver](c.Impl)
	return ok
}
