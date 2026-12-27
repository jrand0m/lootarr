// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package importer

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/filecheck"
	"github.com/jrand0m/lootarr/internal/store"
)

// Refusals of the recycle area's actions.
var (
	ErrRecycleNotFound = errors.New("no such recycled file")
	ErrStateChanged    = errors.New("the recycled file changed")
	ErrUnavailable     = errors.New("the root folder is not reachable")
	ErrKindInactive    = errors.New("files change only for media kinds in active mode")
	ErrOccupied        = errors.New("another file is in the way")
)

// evRelink is the evidence key of what a restore links the file to again.
const evRelink = "relink"

// recycleEvidence describes a library file being recycled.
func (s *Service) recycleEvidence(ctx context.Context, cause string, f domain.LibraryFile) map[string]any {
	ev := map[string]any{"cause": cause}
	if f.ID != 0 {
		ev["item"], ev["quality"], ev["kind"] = f.Item.String(), f.Quality, string(f.Item.Kind)
	}
	if fi, err := os.Lstat(f.Path); err == nil {
		ev["size"] = fi.Size()
	}
	if s.d.Titles != nil && f.Item.ID != 0 {
		if t := s.d.Titles(ctx, []domain.ItemRef{f.Item}); len(t) == 1 && t[0].Title != "" {
			ev["title"] = t[0].Title
		}
	}
	if items := s.linkedItems(ctx, f); len(items) > 0 {
		ev[evRelink] = &relink{Items: items, File: f}
	}
	return ev
}

// linkedItems are the items a library file is the file of: its movie or
// track, or every episode that uses it.
func (s *Service) linkedItems(ctx context.Context, f domain.LibraryFile) []domain.ItemRef {
	if f.ID == 0 {
		return nil // a file no record holds
	}
	if f.Item.Kind != domain.KindTV || s.d.TV == nil {
		return []domain.ItemRef{f.Item}
	}
	e, err := s.d.TV.Episode(ctx, f.Item.ID)
	if err != nil {
		return []domain.ItemRef{f.Item}
	}
	all, _ := s.d.TV.Episodes(ctx, e.SeriesID)
	var out []domain.ItemRef
	for _, ep := range all {
		if ep.FileID == f.ID {
			out = append(out, ep.Ref())
		}
	}
	if len(out) == 0 {
		return []domain.ItemRef{f.Item}
	}
	return out
}

// undoRecycle puts a recycled file back and links it as its items' current
// file again. It refuses when a file is in the way, at the path or as an
// item's current file, so it never replaces anything; Restore clears the
// way first when the owner agreed.
func (s *Service) undoRecycle(ctx context.Context, payload string) error {
	var m moveRecord
	if err := json.Unmarshal([]byte(payload), &m); err != nil {
		return err
	}
	if err := s.canPutBack(ctx, m); err != nil {
		return err
	}
	if err := move(m.To, m.From, nil); err != nil {
		return err
	}
	_ = os.Remove(filepath.Dir(m.To)) // the entry folder, now empty
	items := s.relinkRestored(ctx, m)
	s.publishAs("user", domain.EvFileRestored, items, domain.FileEventData{Path: m.From, RecyclePath: m.To, Reason: "restored"})
	s.d.Log.Info("file restored", "path", m.From, "from", m.To, "items", len(items))
	return nil
}

// canPutBack checks the recycled file can go back with nothing replaced.
func (s *Service) canPutBack(ctx context.Context, m moveRecord) error {
	if !s.reachable(m.To) || !s.reachable(m.From) {
		return ErrUnavailable
	}
	if !exists(m.To) {
		return fmt.Errorf("%w: %s is gone", ErrStateChanged, m.To)
	}
	if exists(m.From) {
		return fmt.Errorf("%w: a file already exists at %s", ErrOccupied, m.From)
	}
	if m.Relink == nil {
		return nil
	}
	kind, _ := oneKind(m.Relink.Items)
	if !s.d.Modes.Active(kind) {
		return ErrKindInactive
	}
	if cur := owned(s.currentUses(ctx, m.Relink.Items)); len(cur) > 0 {
		return fmt.Errorf("%w: %s is the current file", ErrOccupied, strings.Join(pathsOf(cur), ", "))
	}
	return nil
}

// owned drops the files other items share: they stay for them.
func owned(uses []fileUse) []fileUse {
	var out []fileUse
	for _, u := range uses {
		if !u.shared {
			out = append(out, u)
		}
	}
	return out
}

func (s *Service) currentUses(ctx context.Context, refs []domain.ItemRef) []fileUse {
	kind, _ := oneKind(refs)
	link, ok := s.linkerOf(kind)
	if !ok {
		return nil
	}
	uses, _ := link.current(ctx, refs)
	return uses
}

// relinkRestored links a restored file to its items when they still exist
// and have no other file (a restore clears the way first); otherwise it
// stays on disk for the owner to adopt.
func (s *Service) relinkRestored(ctx context.Context, m moveRecord) []domain.EventItem {
	if m.Relink == nil {
		return nil
	}
	f := m.Relink.File
	r := s.Adopt(ctx, AdoptRequest{Path: m.From, Items: m.Relink.Items, Quality: &f, Actor: "user", Cause: CauseRestore})
	if r.Outcome != AdoptAdopted {
		return nil
	}
	return r.Items
}

// RestoreResult is what a restore did.
type RestoreResult struct {
	ID       int64              `json:"id"`
	Path     string             `json:"path"`
	Items    []domain.EventItem `json:"items"`
	Relinked bool               `json:"relinked"`
	Replaced string             `json:"replaced,omitempty"`
	// ReplacedAction is the recycle action of the replaced file (its Undo).
	ReplacedAction int64 `json:"replacedAction,omitempty"`
}

// OccupiedError names the files in the way of a restore.
type OccupiedError struct{ Paths []string }

func (e OccupiedError) Error() string {
	return "the current file " + strings.Join(e.Paths, ", ") + " is in the way"
}

// Unwrap makes errors.Is(err, ErrOccupied) hold.
func (e OccupiedError) Unwrap() error { return ErrOccupied }

// Restore puts a recycled file back as its item's current file, also after
// the undo window while the file exists. A file in the way (at the original
// path, or the item's current file) is refused unless replace is set; then
// it moves to the recycle area first.
func (s *Service) Restore(ctx context.Context, id int64, replace bool, actor string) (RestoreResult, error) {
	a, m, err := s.recycleAction(ctx, id)
	if err != nil {
		return RestoreResult{}, err
	}
	if err := s.restorable(a, m); err != nil {
		return RestoreResult{}, err
	}
	res := RestoreResult{ID: id, Path: m.From}
	if err := s.clearWay(ctx, m, replace, &res); err != nil {
		return res, err
	}
	if _, err := s.d.Rules.Restore(ctx, id, cmp.Or(actor, "user")); err != nil {
		return res, err
	}
	if f, ok, _ := s.d.Library.FileByPath(ctx, m.From); ok {
		res.Relinked, res.Items = true, s.titles(ctx, s.linkedItems(ctx, f))
	}
	return res, nil
}

// recycleAction loads a recycle action and its move record. An unknown id,
// an action of another rule or one without a move record is not found; a
// failing read is its own error.
func (s *Service) recycleAction(ctx context.Context, id int64) (store.RuleAction, moveRecord, error) {
	var m moveRecord
	a, _, err := s.d.RuleStore.Action(ctx, id)
	if err == nil && (!slices.Contains(recycling, a.RuleID) || json.Unmarshal([]byte(a.Undo), &m) != nil) {
		err = ErrRecycleNotFound
	}
	return a, m, err
}

// restorable refuses a restore that cannot work as things are.
func (s *Service) restorable(a store.RuleAction, m moveRecord) error {
	switch {
	case a.Status != "acted":
		return fmt.Errorf("%w: the file is %s", ErrStateChanged, a.Status)
	case !s.reachable(m.To) || !s.reachable(m.From):
		return ErrUnavailable
	case !exists(m.To):
		return fmt.Errorf("%w: %s is gone", ErrStateChanged, m.To)
	case !s.d.Modes.Active(actionKind(a, m)):
		return ErrKindInactive
	}
	return nil
}

// actionKind is the media kind of a recycled file's items.
func actionKind(a store.RuleAction, m moveRecord) domain.MediaKind {
	if m.Relink != nil && len(m.Relink.Items) > 0 {
		return m.Relink.Items[0].Kind
	}
	if k, ok := a.Evidence["kind"].(string); ok && k != "" {
		return domain.MediaKind(k)
	}
	item, _ := a.Evidence["item"].(string)
	kind, _, _ := strings.Cut(item, ":")
	return domain.MediaKind(kind)
}

// reachable reports whether the root folder holding path (or the data
// folder's recycle area) can be trusted now. Storage lootarr waits for is
// not touched.
func (s *Service) reachable(path string) bool {
	root, ok := s.rootFolderOf(path)
	if !ok {
		return true // the data folder's area
	}
	return s.d.Storage.Check("", root) == nil && filecheck.ProbeRoot(root) == nil
}

// clearWay recycles what stands in the way of a restore when replace is set,
// and refuses otherwise.
func (s *Service) clearWay(ctx context.Context, m moveRecord, replace bool, res *RestoreResult) error {
	way := s.inTheWay(ctx, m)
	if len(way) == 0 {
		return nil
	}
	if !replace {
		return OccupiedError{Paths: pathsOf(way)}
	}
	for _, u := range way {
		id, err := s.recycleFile(ctx, RuleUpgradeReplace, CauseRestore, u.file)
		if err != nil {
			return err
		}
		res.Replaced, res.ReplacedAction = u.file.Path, id
	}
	return nil
}

// inTheWay are the files a restore would replace: the file at the original
// path (tracked or not) and the items' current files.
func (s *Service) inTheWay(ctx context.Context, m moveRecord) []fileUse {
	var out []fileUse
	if exists(m.From) {
		f, ok, _ := s.d.Library.FileByPath(ctx, m.From)
		if !ok {
			f = domain.LibraryFile{Path: m.From}
		}
		out = append(out, fileUse{file: f})
	}
	if m.Relink == nil {
		return out
	}
	for _, u := range owned(s.currentUses(ctx, m.Relink.Items)) {
		if u.file.Path != m.From {
			out = append(out, u)
		}
	}
	return out
}
