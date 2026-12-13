// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package keeper

import (
	"context"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/store"
)

// Events reports the event types OnEvent handles.
func Events(t domain.EventType) bool {
	return t == domain.EvDownloadCompleted || t == domain.EvImportBlocked || t == domain.EvDownloadRemoved || t == domain.EvFileDeleted
}

// OnEvent runs the sync when a download completes or its import skipped it
// (a repeat download), records the removal of a grabbed torrent's download
// and looks at library files gone missing.
func (s *Service) OnEvent(ctx context.Context, ev domain.Event) {
	switch ev.Type {
	case domain.EvDownloadCompleted, domain.EvImportBlocked:
		s.warn("run the torrent sync", s.d.Jobs.RunNow(SyncJob))
	case domain.EvDownloadRemoved:
		s.recordRemoval(ctx, ev)
	case domain.EvFileDeleted:
		s.onFileDeleted(ctx, ev)
	}
}

// recordRemoval records on a download's torrent record that the download
// was removed, unless the record already has a removal. The torrent leaves
// the archive's view of its client only when a planned removal got past
// the client; otherwise it may still be there (its client was not reached)
// and the next sync tells.
func (s *Service) recordRemoval(ctx context.Context, ev domain.Event) {
	data, ok := ev.Data.(domain.DownloadEventData)
	if !ok {
		return
	}
	rec, ok, err := s.d.Torrents.ByDownload(ctx, data.DownloadID)
	if !ok || rec.Removal != nil { // a failed read finds none
		s.warn("find the torrent of a removed download", err, "download", data.DownloadID)
		return
	}
	at := ev.OccurredAt
	if at.IsZero() {
		at = s.d.Now()
	}
	rm := store.TorrentRemoval{At: at.UTC(), Reason: data.Reason, Cause: data.Cause, By: ev.Actor,
		FilesRemoved: data.FilesRemoved, FilesKept: data.FilesKept}
	record := s.d.Torrents.RecordRemoval
	if leftClient(rec) {
		record = s.d.Torrents.MarkRemoved
	}
	s.warn("record the removal of a torrent", record(ctx, rec.ID, rm), "torrent", rec.Name)
}

// leftClient reports a record whose planned removal got past its client.
func leftClient(rec store.TorrentRecord) bool {
	if rec.Plan == nil {
		return false
	}
	p, err := decodePlan(rec.Plan)
	return err == nil && p.Step != StepPlanned
}
