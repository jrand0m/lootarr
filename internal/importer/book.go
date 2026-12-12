// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package importer

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/jrand0m/lootarr/internal/books"
	"github.com/jrand0m/lootarr/internal/booktag"
	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/music"
	"github.com/jrand0m/lootarr/internal/parse"
	"github.com/jrand0m/lootarr/internal/store"
)

// Books is the book library the importer files books into.
type Books interface {
	ImportTarget(ctx context.Context, unitID int64, name string) (books.ImportTarget, error)
	Assignment(ctx context.Context, downloadID int64) (books.Assignment, bool, error)
	Block(ctx context.Context, downloadID, unitID int64, m books.Match) error
	FileUnit(ctx context.Context, downloadID, unitID int64, files []domain.BookFile) error
	FilePath(t books.ImportTarget, part, parts int, ext, original string) string
}

// errBooksOff refuses a book import while books are not running.
var errBooksOff = errors.New("books are disabled")

// bookImport is one book download being imported.
type bookImport struct {
	d       store.StoredDownload
	t       books.ImportTarget
	title   string // the grabbed release's title
	items   []domain.EventItem
	profile decide.QualityProfile
	owner   *books.Assignment // the owner's choice, when made
}

// runBooks matches the payload to its unit and files it, or keeps the
// import blocked with its candidates for the owner.
func (s *Service) runBooks(ctx context.Context, d store.StoredDownload) result {
	in, err := s.loadBook(ctx, d)
	if err != nil {
		return blocked(d.ID, "no-match", itemsOf(d), err.Error())
	}
	files, r, ok := s.payload(ctx, d, in.items)
	if !ok {
		return r
	}
	m := in.match(bookFiles(files, in.t.Unit.Format))
	s.d.Log.Info("import: book", "download", d.ID, "unit", in.t.Unit.ID, "files", len(m.Files), "confidence", m.Confidence,
		"evidence", m.Evidence, "reason", m.Reason)
	if !m.Accepted() {
		s.warn("keep blocked book import", s.d.Books.Block(ctx, d.ID, in.t.Unit.ID, m), "download", d.ID)
		return blocked(d.ID, m.Reason, in.items, blockText(in.t, m))
	}
	return s.placeBook(ctx, in, m, byRel(files))
}

func (s *Service) loadBook(ctx context.Context, d store.StoredDownload) (bookImport, error) {
	in := bookImport{d: d, title: d.Title}
	unitID, ok := linkedUnit(d)
	switch {
	case !ok:
		return in, errors.New("download has no linked book")
	case s.d.Books == nil:
		return in, errBooksOff
	}
	if g, ok, err := s.d.Queue.GrabOf(ctx, d); err == nil && ok {
		in.title = g.Release.Title
	}
	a, assigned, err := s.d.Books.Assignment(ctx, d.ID)
	if err != nil {
		return in, err
	}
	if assigned {
		unitID, in.owner = a.UnitID, &a
	}
	if in.t, err = s.d.Books.ImportTarget(ctx, unitID, in.title); err != nil {
		return in, err
	}
	in.items = []domain.EventItem{books.UnitItem(in.t.Author, in.t.Work, in.t.Unit)}
	in.profile = books.QualityProfile(in.t.Author, in.t.Unit.Format)
	return in, nil
}

func linkedUnit(d store.StoredDownload) (int64, bool) {
	for _, l := range d.Links {
		if l.Item.Kind == domain.KindBook {
			return l.Item.ID, true
		}
	}
	return 0, false
}

// bookFiles reads the evidence of the payload's files of a format.
func bookFiles(files []File, f domain.BookFormat) []books.PayloadFile {
	var out []books.PayloadFile
	for _, file := range files {
		if file.Class == ClassExecutable || !books.IsFormat(file.Rel, f) {
			continue
		}
		ev, _ := booktag.Read(file.Path)
		out = append(out, books.PayloadFile{Rel: file.Rel, Size: file.Size, Evidence: ev})
	}
	return out
}

// match is the owner's assignment, or what the evidence says.
func (in bookImport) match(files []books.PayloadFile) books.Match {
	if in.owner == nil {
		return books.MatchPayload(in.t, files)
	}
	var ordered []books.PayloadFile
	for _, rel := range in.owner.Order {
		if i := slices.IndexFunc(files, func(f books.PayloadFile) bool { return f.Rel == rel }); i >= 0 {
			ordered = append(ordered, files[i])
		}
	}
	m := books.Match{Files: books.Numbered(ordered), Confidence: 1, EditionID: in.owner.EditionID, Evidence: books.ReasonOwner}
	if len(ordered) == 0 {
		m.Reason, m.Confidence = books.ReasonNoFiles, 0
	}
	return m
}

// blockText says why a book import needs the owner.
func blockText(t books.ImportTarget, m books.Match) string {
	name := books.UnitItem(t.Author, t.Work, t.Unit).Title
	switch m.Reason {
	case books.ReasonNoFiles:
		return fmt.Sprintf("no %s files in the payload for %s", t.Unit.Format, name)
	case books.ReasonDifferentBook:
		return "the files carry the ISBN of another book in the library, not " + name
	}
	return fmt.Sprintf("the files match %s too loosely to import unattended (confidence %.1f); pick the book in manual import", name, m.Confidence)
}

// bookCandidate is the quality of a new book file: from the release title,
// or the file's own name when the title names no file type.
func bookCandidate(title, file string, f domain.BookFormat, p decide.QualityProfile) candidate {
	b := parse.ParseBook(title)
	if !b.Container.Known {
		b.Container = parse.ParseBook(filepath.Base(file)).Container
	}
	q, _ := decide.BookQualityOf(b, nil, parse.BookFamily(f))
	score, _ := p.ScoreTitle(title)
	return candidate{quality: q, parsed: parse.ParsedRelease{Group: b.Group}, score: score}
}

// placeBook places the unit's files in part order, replacing the unit's
// earlier files on an upgrade, and links them to the unit.
func (s *Service) placeBook(ctx context.Context, in bookImport, m books.Match, files map[string]File) result {
	root := in.t.Author.RootFolder
	if err := s.room(root); err != nil {
		return s.placeFailure(root, in.d.ID, in.items, err)
	}
	cur, err := s.d.Library.FilesOf(ctx, in.t.Unit.Ref())
	if err != nil {
		return s.placeFailure(root, in.d.ID, in.items, err)
	}
	cand := bookCandidate(in.title, m.Files[0].Rel, in.t.Unit.Format, in.profile)
	fresh := s.alreadyImported(ctx, in.d.ID, m.Files, files)
	if why, ok := notUpgrade(in.profile, cur, cand, fresh); ok {
		return blocked(in.d.ID, "not-upgrade", in.items, why)
	}
	it := domain.ImportItem{Item: in.t.Unit.Ref(), Outcome: "imported", Quality: cand.quality.Name}
	links, err := s.placeBookFiles(ctx, in, m, files, cand, cur, &it)
	if err != nil {
		return s.placeFailure(root, in.d.ID, in.items, err)
	}
	if !fresh && len(cur) > 0 {
		it.Outcome, it.ReplacedPaths = "upgraded", s.retireAll(ctx, cur, it.NewPaths)
	}
	if err := s.d.Books.FileUnit(ctx, in.d.ID, in.t.Unit.ID, links); err != nil {
		return s.placeFailure(root, in.d.ID, in.items, recordError(err))
	}
	o := domain.ImportOutcome{DownloadID: in.d.ID, Status: domain.ImportImported, Items: []domain.ImportItem{it}}
	return result{outcome: o, folders: []string{filepath.Dir(it.NewPaths[0])}, items: in.items}
}

// notUpgrade answers why a new import does not improve on the unit's files
// (a re-run of the same import always goes through).
func notUpgrade(p decide.QualityProfile, cur []domain.LibraryFile, cand candidate, fresh bool) (string, bool) {
	have := music.Current(p, cur)
	if have == nil || fresh {
		return "", false
	}
	ok, why := decide.IsUpgrade(p, *have, cand.upgrade())
	return why, !ok
}

// placeBookFiles places every part and answers the links to the unit.
func (s *Service) placeBookFiles(ctx context.Context, in bookImport, m books.Match, files map[string]File, cand candidate, cur []domain.LibraryFile,
	it *domain.ImportItem) ([]domain.BookFile, error) {
	links := make([]domain.BookFile, 0, len(m.Files))
	for _, pf := range m.Files {
		dest, id, err := s.placeBookFile(ctx, in, pf, files[pf.Rel], len(m.Files), cand, cur)
		if err != nil {
			return nil, err
		}
		it.NewPaths = append(it.NewPaths, dest)
		links = append(links, domain.BookFile{FileID: id, UnitID: in.t.Unit.ID, EditionID: m.EditionID, Part: pf.Part})
	}
	return links, nil
}

// alreadyImported reports whether every file was imported by this download
// before (a re-run after a crash).
func (s *Service) alreadyImported(ctx context.Context, downloadID int64, pfs []books.PayloadFile, files map[string]File) bool {
	for _, pf := range pfs {
		if _, _, ok, err := s.d.Library.ImportRecord(ctx, downloadID, files[pf.Rel].Path); err != nil || !ok {
			return false
		}
	}
	return true
}

// placeBookFile places one file (idempotent per download and file) and
// records it for the unit.
func (s *Service) placeBookFile(ctx context.Context, in bookImport, pf books.PayloadFile, f File, parts int, cand candidate,
	cur []domain.LibraryFile) (string, int64, error) {
	if dest, id, ok, err := s.d.Library.ImportRecord(ctx, in.d.ID, f.Path); err == nil && ok {
		return dest, id, nil
	}
	dest := s.d.Books.FilePath(in.t, pf.Part, parts, filepath.Ext(f.Path), f.Path)
	i := slices.IndexFunc(cur, func(c domain.LibraryFile) bool { return c.Path == dest })
	var at domain.LibraryFile
	if i >= 0 {
		at = cur[i]
	}
	if _, err := s.put(ctx, f.Path, dest, at, i >= 0); err != nil {
		return "", 0, err
	}
	lf, err := s.d.Library.SaveFile(ctx, domain.LibraryFile{Item: in.t.Unit.Ref(), Path: dest, Size: f.Size, Quality: string(cand.quality.ID),
		FormatScore: cand.score, Group: cand.parsed.Group.Value, Revision: 1, AddedAt: s.d.Now().UTC()})
	if err == nil {
		err = s.d.Library.RecordImport(ctx, in.d.ID, f.Path, dest, lf.ID)
	}
	if err != nil {
		return "", 0, recordError(err)
	}
	return dest, lf.ID, nil
}

// retireAll recycles the unit's earlier files the new ones did not take the
// place of, and lists every path replaced.
func (s *Service) retireAll(ctx context.Context, cur []domain.LibraryFile, placed []string) []string {
	var out []string
	for _, f := range cur {
		if slices.Contains(placed, f.Path) || s.retire(ctx, f) {
			out = append(out, f.Path)
		}
	}
	return out
}
