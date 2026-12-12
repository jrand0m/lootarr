// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package importer

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/parse"
)

// Outcomes of an adoption.
const (
	AdoptAdopted      = "adopted"
	AdoptWould        = "would-adopt"   // the kind is in shadow mode: nothing changed
	AdoptOccupied     = "occupied"      // an item already has a file and Replace is off
	AdoptStateChanged = "state-changed" // the file or the items are not what the request expects
	AdoptKindInactive = "kind-inactive" // the kind is disabled
	AdoptFailed       = "failed"
)

// Causes recorded with a file recycled to make room for another one.
const (
	CauseUpgrade = "upgrade"
	CauseDelete  = "delete"
	CauseRestore = "restore"
	CauseAdopt   = "adopt"
)

// AdoptRequest links a file already in a root folder to its items where it
// lies: one movie, the episodes the file holds, or tracks.
type AdoptRequest struct {
	Path  string
	Items []domain.ItemRef
	// Quality is the file's recorded quality (a restore); nil reads it from
	// the file name.
	Quality *domain.LibraryFile
	// Replace recycles the items' current files first.
	Replace bool
	Actor   string
	// Cause is recorded with the files recycled to make room (adopt when empty).
	Cause string
}

// AdoptResult is what an adoption did.
type AdoptResult struct {
	Outcome         string             `json:"outcome"`
	Items           []domain.EventItem `json:"items,omitempty"`
	Current         []string           `json:"current,omitempty"`  // the items' files that stand in the way
	Replaced        []string           `json:"replaced,omitempty"` // files moved to the recycle area
	ReplacedActions []int64            `json:"-"`
	Message         string             `json:"message,omitempty"`
}

// fileUse is one current file of the items being linked; shared files are
// also used by items outside the request and stay for them.
type fileUse struct {
	file   domain.LibraryFile
	shared bool
}

// linker reads and sets the files of one kind's items.
type linker struct {
	current func(ctx context.Context, refs []domain.ItemRef) ([]fileUse, error)
	set     func(ctx context.Context, refs []domain.ItemRef, fileID int64) error
}

var errNoItem = errors.New("an item to link is not in the library")

// Adopt links a file in place. It never moves or renames the adopted file;
// with Replace the items' current files go to the recycle area first.
func (s *Service) Adopt(ctx context.Context, req AdoptRequest) AdoptResult {
	kind, ok := oneKind(req.Items)
	if !ok {
		return AdoptResult{Outcome: AdoptStateChanged, Message: "the items must be of one media kind"}
	}
	size, msg := s.adoptable(ctx, req.Path, req.Cause != CauseRestore)
	if msg != "" {
		return AdoptResult{Outcome: AdoptStateChanged, Message: msg}
	}
	if out, stop := modeOutcome(s.d.Modes.Of(kind)); stop {
		return AdoptResult{Outcome: out, Items: s.titles(ctx, req.Items)}
	}
	link, ok := s.linkerOf(kind)
	if !ok {
		return AdoptResult{Outcome: AdoptStateChanged, Message: "files of this kind cannot be linked yet"}
	}
	uses, err := link.current(ctx, req.Items)
	if err != nil {
		return AdoptResult{Outcome: AdoptStateChanged, Message: err.Error()}
	}
	if len(uses) > 0 && !req.Replace {
		return AdoptResult{Outcome: AdoptOccupied, Items: s.titles(ctx, req.Items), Current: pathsOf(uses)}
	}
	return s.link(ctx, req, link, uses, size)
}

// link recycles the files in the way, records the adopted file and links it.
func (s *Service) link(ctx context.Context, req AdoptRequest, link linker, uses []fileUse, size int64) AdoptResult {
	res := AdoptResult{Outcome: AdoptAdopted, Items: s.titles(ctx, req.Items)}
	for _, u := range uses {
		if u.shared {
			continue // other items keep it
		}
		id, err := s.recycleFile(ctx, RuleUpgradeReplace, cmpOr(req.Cause, CauseAdopt), u.file)
		if err != nil {
			return AdoptResult{Outcome: AdoptFailed, Message: err.Error()}
		}
		res.Replaced, res.ReplacedActions = append(res.Replaced, u.file.Path), append(res.ReplacedActions, id)
	}
	f := adoptedFile(req, size, s.d.Now().UTC())
	f, err := s.d.Library.SaveFile(ctx, f)
	if err == nil {
		err = link.set(ctx, req.Items, f.ID)
	}
	if err != nil {
		return AdoptResult{Outcome: AdoptFailed, Message: err.Error(), Replaced: res.Replaced}
	}
	s.announceAdopted(req, f, res)
	return res
}

func (s *Service) announceAdopted(req AdoptRequest, f domain.LibraryFile, res AdoptResult) {
	o := domain.ImportOutcome{Status: domain.ImportImported}
	for _, it := range res.Items {
		o.Items = append(o.Items, domain.ImportItem{Item: it.Ref, Outcome: "imported", NewPaths: []string{f.Path},
			ReplacedPaths: res.Replaced, Quality: qualityName(f.Quality), Placement: domain.PlacementInPlace})
	}
	s.publishAs(req.Actor, domain.EvImportCompleted, res.Items, domain.ImportEventData{Outcome: o, Folders: []string{filepath.Dir(f.Path)}})
	if req.Cause == CauseRestore {
		return // the restore logs its own line
	}
	s.d.Log.Info("file adopted", "path", f.Path, "items", len(res.Items), "quality", f.Quality, "replaced", len(res.Replaced))
}

// adoptable checks the file is a regular file (in a root folder when inRoot)
// that no library record holds, and returns its size or why not. A restored
// file goes back where it was, root folder or not.
func (s *Service) adoptable(ctx context.Context, path string, inRoot bool) (int64, string) {
	fi, err := os.Lstat(path)
	if err != nil || !fi.Mode().IsRegular() {
		return 0, "the file is gone"
	}
	if _, ok := s.rootFolderOf(path); inRoot && !ok {
		return 0, "the file is outside every root folder"
	}
	if _, tracked, err := s.d.Library.FileByPath(ctx, path); err != nil || tracked {
		return 0, "the file already belongs to an item"
	}
	return fi.Size(), ""
}

// modeOutcome stops an adoption for a kind that is not active.
func modeOutcome(m domain.KindMode) (string, bool) {
	switch m {
	case domain.ModeShadow:
		return AdoptWould, true
	case domain.ModeDisabled:
		return AdoptKindInactive, true
	}
	return "", false
}

// oneKind is the media kind shared by every ref.
func oneKind(refs []domain.ItemRef) (domain.MediaKind, bool) {
	if len(refs) == 0 {
		return "", false
	}
	for _, r := range refs[1:] {
		if r.Kind != refs[0].Kind {
			return "", false
		}
	}
	return refs[0].Kind, true
}

func pathsOf(uses []fileUse) []string {
	out := make([]string, len(uses))
	for i, u := range uses {
		out[i] = u.file.Path
	}
	return out
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// adoptedFile is the library record of an adopted file: the given quality,
// or the one its name states.
func adoptedFile(req AdoptRequest, size int64, now time.Time) domain.LibraryFile {
	f := domain.LibraryFile{Item: req.Items[0], Path: req.Path, Size: size, AddedAt: now}
	if q := req.Quality; q != nil {
		f.Quality, f.FormatScore, f.Group, f.Revision, f.Edition = q.Quality, q.FormatScore, q.Group, q.Revision, q.Edition
		return f
	}
	name := filepath.Base(req.Path)
	if req.Items[0].Kind == domain.KindMusic {
		m := parse.ParseMusic(name)
		m.Format = parse.Field[parse.AudioFormat]{Value: formatOfExt(name), Known: formatOfExt(name) != ""}
		q, _ := decide.AudioQualityOf(m)
		f.Quality, f.Group, f.Revision = string(q.ID), m.Group.Value, 1
		return f
	}
	p := parse.ParseRelease(strings.TrimSuffix(name, filepath.Ext(name)))
	q, _ := decide.QualityOf(p)
	f.Quality, f.Group, f.Revision, f.Edition = string(q.ID), p.Group.Value, p.Revision(), p.Edition.Value
	return f
}

// qualityName is the display name of a quality id.
func qualityName(id string) string {
	if q, ok := decide.LookupQuality(decide.QualityID(id)); ok {
		return q.Name
	}
	return id
}

// titles names the refs for events and answers.
func (s *Service) titles(ctx context.Context, refs []domain.ItemRef) []domain.EventItem {
	if s.d.Titles != nil {
		return s.d.Titles(ctx, refs)
	}
	out := make([]domain.EventItem, len(refs))
	for i, r := range refs {
		out[i] = domain.EventItem{Ref: r}
	}
	return out
}

// linkerOf is the linker of a kind whose module is wired.
func (s *Service) linkerOf(k domain.MediaKind) (linker, bool) {
	switch {
	case k == domain.KindMovie && s.d.Movies != nil:
		return linker{current: s.movieFiles, set: s.setMovieFile}, true
	case k == domain.KindTV && s.d.TV != nil:
		return linker{current: s.episodeFiles, set: s.setEpisodeFile}, true
	case k == domain.KindMusic && s.d.Music != nil:
		return linker{current: s.trackFiles, set: s.setTrackFile}, true
	}
	return linker{}, false
}

// usesOf loads the distinct current files by id.
func (s *Service) usesOf(ctx context.Context, ids []int64, shared func(int64) bool) []fileUse {
	seen := map[int64]bool{}
	var out []fileUse
	for _, id := range ids {
		if id == 0 || seen[id] {
			continue
		}
		seen[id] = true
		if f, ok, err := s.d.Library.File(ctx, id); err == nil && ok {
			out = append(out, fileUse{file: f, shared: shared(id)})
		}
	}
	return out
}

func notShared(int64) bool { return false }

func (s *Service) movieFiles(ctx context.Context, refs []domain.ItemRef) ([]fileUse, error) {
	var ids []int64
	for _, r := range refs {
		m, err := s.d.Movies.Get(ctx, r.ID)
		if err != nil {
			return nil, errNoItem
		}
		ids = append(ids, m.FileID)
	}
	return s.usesOf(ctx, ids, notShared), nil
}

func (s *Service) setMovieFile(ctx context.Context, refs []domain.ItemRef, fileID int64) error {
	for _, r := range refs {
		if err := s.d.Movies.SetFile(ctx, r.ID, fileID); err != nil {
			return err
		}
	}
	return nil
}

// episodeFiles are the current files of the episodes; a file that episodes
// outside the request also use is shared.
func (s *Service) episodeFiles(ctx context.Context, refs []domain.ItemRef) ([]fileUse, error) {
	var ids []int64
	mine := map[int64]bool{}
	var series int64
	for _, r := range refs {
		e, err := s.d.TV.Episode(ctx, r.ID)
		if err != nil {
			return nil, errNoItem
		}
		ids, mine[e.ID], series = append(ids, e.FileID), true, e.SeriesID
	}
	all, err := s.d.TV.Episodes(ctx, series)
	if err != nil {
		return nil, err
	}
	shared := func(fileID int64) bool {
		for _, e := range all {
			if e.FileID == fileID && !mine[e.ID] {
				return true
			}
		}
		return false
	}
	return s.usesOf(ctx, ids, shared), nil
}

func (s *Service) setEpisodeFile(ctx context.Context, refs []domain.ItemRef, fileID int64) error {
	ids := make([]int64, len(refs))
	for i, r := range refs {
		ids[i] = r.ID
	}
	return s.d.TV.SetEpisodeFile(ctx, ids, fileID)
}

func (s *Service) trackFiles(ctx context.Context, refs []domain.ItemRef) ([]fileUse, error) {
	var ids []int64
	for _, r := range refs {
		t, err := s.d.Music.Track(ctx, r.ID)
		if err != nil {
			return nil, errNoItem
		}
		ids = append(ids, t.FileID)
	}
	return s.usesOf(ctx, ids, notShared), nil
}

func (s *Service) setTrackFile(ctx context.Context, refs []domain.ItemRef, fileID int64) error {
	for _, r := range refs {
		if err := s.d.Music.SetTrackFile(ctx, r.ID, fileID); err != nil {
			return err
		}
	}
	return nil
}
