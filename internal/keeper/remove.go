// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package keeper

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/lifecycle"
	"github.com/jrand0m/lootarr/internal/queue"
	"github.com/jrand0m/lootarr/internal/store"
)

// Steps of a removal; a restart resumes at the step stored.
const (
	StepPlanned       = "planned"        // the plan is stored; the client was not asked yet
	StepClientRemoved = "client-removed" // the client let go of the torrent
	StepFilesDeleted  = "files-deleted"  // lootarr deleted the files it may delete
)

// Who asked for a removal.
const (
	ByAutomation = "automation"
	ByUser       = "user"
)

// RemovalPlan is a removal in progress, stored on the torrent record before
// the client is asked and cleared once the removal is recorded.
type RemovalPlan struct {
	Mode     lifecycle.Mode          `json:"mode"`
	Cause    string                  `json:"cause"`
	Reason   string                  `json:"reason"`
	By       string                  `json:"by"`
	Download int64                   `json:"download,omitempty"` // 0 for a torrent lootarr did not grab
	Delete   []lifecycle.FileVerdict `json:"delete,omitempty"`   // with the size and time the re-check expects
	Kept     int                     `json:"kept,omitempty"`     // files the disposal keeps
	Step     string                  `json:"step"`
	At       time.Time               `json:"at"`
	// Removed and Failed count the files deleted and the planned ones kept
	// because they failed the re-check (set at files-deleted).
	Removed int `json:"removed,omitempty"`
	Failed  int `json:"failed,omitempty"`
}

// newPlan is the plan of a disposal.
func newPlan(d lifecycle.Decision, disp lifecycle.Disposal, download int64, by string, now time.Time) RemovalPlan {
	return RemovalPlan{Mode: disp.Mode, Cause: d.Cause, Reason: d.Reason, By: by, Download: download, Delete: disp.Delete,
		Kept: len(disp.Kept), Step: StepPlanned, At: now}
}

// decodePlan reads a stored plan.
func decodePlan(b []byte) (RemovalPlan, error) {
	var p RemovalPlan
	err := json.Unmarshal(b, &p)
	return p, err
}

func (s *Service) savePlan(ctx context.Context, id int64, p RemovalPlan) error {
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return s.d.Torrents.SetPlan(ctx, id, b)
}

// remove stores the plan and carries it out; downloads are lootarr's
// downloads of the torrent, the plan's own first.
func (s *Service) remove(ctx context.Context, rec store.TorrentRecord, p RemovalPlan, downloads []int64) error {
	if err := s.savePlan(ctx, rec.ID, p); err != nil {
		return err
	}
	return s.carryOut(ctx, rec, p, downloads)
}

// carryOut takes a stored plan to its end, from the step it reached.
func (s *Service) carryOut(ctx context.Context, rec store.TorrentRecord, p RemovalPlan, downloads []int64) error {
	var err error
	if p.Download != 0 {
		err = s.removeDownloads(ctx, rec, p, downloads)
	} else {
		err = s.removeUntracked(ctx, rec, p)
	}
	if refused(err) {
		return s.drop(ctx, rec, err)
	}
	return err
}

// refused reports a removal the queue will not make now (held download,
// inactive kind, a live download holding the hash).
func refused(err error) bool {
	var mode domain.ModeError
	return errors.Is(err, queue.ErrHeld) || errors.Is(err, queue.ErrTracked) || errors.Is(err, queue.ErrShadowed) ||
		errors.As(err, &mode)
}

// drop clears a plan the queue refused.
func (s *Service) drop(ctx context.Context, rec store.TorrentRecord, why error) error {
	s.d.Log.Info("torrent removal refused", "torrent", rec.Name, "client", rec.Client, "why", why.Error())
	return s.d.Torrents.SetPlan(ctx, rec.ID, nil)
}

// removeDownloads removes a torrent lootarr grabbed through the queue, one
// download at a time: the queue asks Prepare and Finish, which carry the
// plan through the client and the file deletions.
func (s *Service) removeDownloads(ctx context.Context, rec store.TorrentRecord, p RemovalPlan, downloads []int64) error {
	ids := append([]int64{p.Download}, slices.DeleteFunc(slices.Clone(downloads), func(id int64) bool { return id == p.Download })...)
	actor := domain.ActorAutomation
	if p.By == ByUser {
		actor = domain.ActorUser
	}
	for _, id := range ids {
		if err := s.d.Queue.RemoveAs(ctx, id, actor, p.Reason, p.Cause, queue.RemoveOptions{DeleteFiles: true}); err != nil {
			return err
		}
	}
	return s.settle(ctx, rec.ID)
}

// settle records a removal whose downloads are gone. A plan the queue never
// handed over (its client was not usable) is dropped: the torrent may still
// be in the client, and no file was deleted.
func (s *Service) settle(ctx context.Context, id int64) error {
	rec, ok, err := s.d.Torrents.Get(ctx, id)
	if !ok { // a failed read finds none
		return err
	}
	if rec.Plan == nil {
		s.logRemoval(rec) // recorded from the queue's event
		return nil
	}
	p, err := decodePlan(rec.Plan)
	if err != nil || p.Step == StepPlanned {
		return errors.Join(err, s.d.Torrents.SetPlan(ctx, id, nil))
	}
	return s.finish(ctx, rec, &p)
}

// removeUntracked removes a torrent lootarr did not grab.
func (s *Service) removeUntracked(ctx context.Context, rec store.TorrentRecord, p RemovalPlan) error {
	if p.Step == StepPlanned {
		err := s.d.Queue.RemoveUntracked(ctx, domain.ObjectKey(rec.Client), rec.InfoHash, p.Mode == lifecycle.ModeClientDeletes)
		if err != nil {
			return err
		}
	}
	if err := s.finish(ctx, rec, &p); err != nil {
		return err
	}
	_, err := s.d.Pub.Publish(domain.Event{Type: domain.EvTorrentRemoved, Actor: p.By, Data: domain.TorrentEventData{
		TorrentID: rec.ID, Client: rec.Client, InfoHash: rec.InfoHash, Name: rec.Name, Reason: p.Reason, Cause: p.Cause,
		By: p.By, FilesRemoved: p.Removed, FilesKept: p.Kept + p.Failed}})
	return err
}

// finish deletes what the plan may delete and records the removal.
func (s *Service) finish(ctx context.Context, rec store.TorrentRecord, p *RemovalPlan) error {
	if err := s.advance(ctx, rec, p); err != nil {
		return err
	}
	rm := store.TorrentRemoval{At: s.d.Now().UTC(), Reason: p.Reason, Cause: p.Cause, By: p.By, FilesRemoved: p.Removed,
		FilesKept: p.Kept + p.Failed}
	if err := s.d.Torrents.MarkRemoved(ctx, rec.ID, rm); err != nil {
		return err
	}
	rec.Removal = &rm
	s.logRemoval(rec)
	return nil
}

// logRemoval writes the one line a removal gets (never the magnet).
func (s *Service) logRemoval(rec store.TorrentRecord) {
	if rm := rec.Removal; rm != nil {
		s.d.Log.Info("torrent removed", "torrent", rec.Name, "client", rec.Client, "reason", rm.Reason, "cause", rm.Cause,
			"by", rm.By, "filesRemoved", rm.FilesRemoved, "filesKept", rm.FilesKept)
	}
}

// advance carries a plan whose torrent left its client to files-deleted,
// storing each step.
func (s *Service) advance(ctx context.Context, rec store.TorrentRecord, p *RemovalPlan) error {
	if p.Step == StepPlanned {
		p.Step = StepClientRemoved
		if err := s.savePlan(ctx, rec.ID, *p); err != nil {
			return err
		}
	}
	if p.Step != StepClientRemoved {
		return nil
	}
	p.Removed, p.Failed = s.deleteOwn(ctx, rec, *p)
	p.Step = StepFilesDeleted
	return s.savePlan(ctx, rec.ID, *p)
}

// deleteOwn deletes the planned files lootarr deletes itself, each after a
// re-check, and prunes the folders it emptied. It answers the files deleted
// (by the client too) and the planned ones kept.
func (s *Service) deleteOwn(ctx context.Context, rec store.TorrentRecord, p RemovalPlan) (removed, failed int) {
	if p.Mode == lifecycle.ModeClientDeletes {
		return len(p.Delete), 0 // the client deleted them
	}
	roots := s.d.Roots()
	for _, f := range p.Delete {
		path := filepath.Join(rec.SavePath, f.Path)
		if why := s.recheck(ctx, rec.SavePath, path, f, roots); why != "" {
			s.d.Log.Warn("torrent file kept", "torrent", rec.Name, "file", f.Path, "why", why)
			failed++
			continue
		}
		if err := s.d.FS.Remove(path); err != nil {
			s.d.Log.Warn("torrent file kept", "torrent", rec.Name, "file", f.Path, "why", err.Error())
			failed++
			continue
		}
		removed++
		s.prune(filepath.Dir(path), rec.SavePath, roots)
	}
	return removed, failed
}

// recheck answers why a planned file may not be deleted now, or "".
func (s *Service) recheck(ctx context.Context, savePath, path string, f lifecycle.FileVerdict, roots []string) string {
	if !below(savePath, path) || underAny(path, roots) {
		return "outside the save path or inside the library"
	}
	info, err := s.d.FS.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() != f.Size || !info.ModTime().Equal(f.ModTime) {
		return "changed since it was checked"
	}
	if f.LibraryFile == 0 {
		return ""
	}
	return s.recheckLibrary(ctx, path, f)
}

// recheckLibrary answers why a copy may not go: its library file is gone,
// changed size, or is now the same file.
func (s *Service) recheckLibrary(ctx context.Context, path string, f lifecycle.FileVerdict) string {
	lf, ok, err := s.d.Library.File(ctx, f.LibraryFile)
	if err != nil || !ok {
		return "its library file is gone"
	}
	lib, err := s.d.FS.Lstat(lf.Path)
	if err != nil || lib.Size() != f.Size {
		return "its library file is gone"
	}
	if info, err := s.d.FS.Lstat(path); err != nil || s.d.FS.SameFile(info, lib) || filepath.Clean(lf.Path) == path {
		return "it is the library's file"
	}
	return ""
}

// prune removes the empty folders from dir up to, never including, the
// save path, and never one inside the library.
func (s *Service) prune(dir, savePath string, roots []string) {
	for below(savePath, dir) && !underAny(dir, roots) {
		entries, err := s.d.FS.ReadDir(dir)
		if err != nil || len(entries) > 0 || s.d.FS.Remove(dir) != nil {
			return
		}
		dir = filepath.Dir(dir)
	}
}

// below reports a path strictly below base.
func below(base, path string) bool {
	rel, err := filepath.Rel(base, path)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// underAny reports a path equal to or below any root folder.
func underAny(path string, roots []string) bool {
	return slices.ContainsFunc(roots, func(root string) bool {
		return filepath.Clean(root) == filepath.Clean(path) || below(root, path)
	})
}
