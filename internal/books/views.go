// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package books

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"time"

	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/music"
	"github.com/jrand0m/lootarr/internal/store"
)

// Unit status words.
const (
	StatusMissing     = "missing"
	StatusHave        = "have"
	StatusCutoffUnmet = "cutoff_unmet"
	StatusUnreleased  = "unreleased"
	StatusNotWanted   = "not_wanted"
)

// FileView is one library file of a unit.
type FileView struct {
	FileID  int64  `json:"fileId"`
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	Quality string `json:"quality"`
	Part    int    `json:"part"`
}

// UnitStatus is one unit as the library shows it.
type UnitStatus struct {
	UnitID    int64             `json:"unitId"`
	Format    domain.BookFormat `json:"format"`
	Wanted    bool              `json:"wanted"`
	Monitored bool              `json:"monitored"`
	Status    string            `json:"status"`
	Quality   string            `json:"quality,omitempty"`
	SizeBytes int64             `json:"sizeBytes,omitempty"`
	Parts     int               `json:"parts,omitempty"`
	Files     []FileView        `json:"files,omitempty"`
}

// StatusOf is a unit's status from its files: have, or below the profile's
// cutoff, when it has files; otherwise not wanted, unreleased or missing.
func StatusOf(p decide.QualityProfile, w domain.Work, u domain.BookUnit, files []domain.LibraryFile, now time.Time) UnitStatus {
	st := UnitStatus{UnitID: u.ID, Format: u.Format, Wanted: u.Wanted, Monitored: u.Monitored, Parts: len(files)}
	for _, f := range files {
		st.SizeBytes += f.Size
	}
	cur := music.Current(p, files)
	switch {
	case cur != nil:
		st.Quality = qualityName(cur.Quality)
		st.Status = StatusHave
		if !CutoffMet(p, *cur) {
			st.Status = StatusCutoffUnmet
		}
	case !u.Wanted:
		st.Status = StatusNotWanted
	case !IsPublished(w, now):
		st.Status = StatusUnreleased
	default:
		st.Status = StatusMissing
	}
	return st
}

func qualityName(id decide.QualityID) string {
	if q, ok := decide.LookupQuality(id); ok {
		return q.Name
	}
	return string(id)
}

// CutoffMet reports whether a file reaches the profile's cutoff.
func CutoffMet(p decide.QualityProfile, cur decide.CurrentFile) bool {
	cut, _ := p.Rank(p.Spec().Cutoff)
	rank, ok := p.Rank(cur.Quality)
	return ok && rank >= cut && cur.FormatScore >= p.Spec().CutoffFormatScore
}

// AuthorRow is an author in the library list.
type AuthorRow struct {
	domain.Author
	Ebook     store.FormatCount `json:"ebook"`
	Audiobook store.FormatCount `json:"audiobook"`
	SizeBytes int64             `json:"sizeBytes"`
	CoverURL  string            `json:"coverUrl,omitempty"`
}

// List pages the authors with their per-format wanted and have counts.
func (s *Service) List(ctx context.Context, cursor int64, limit int) ([]AuthorRow, int64, error) {
	rows, next, err := s.d.Repo.ListAuthors(ctx, cursor, limit)
	out := make([]AuthorRow, len(rows))
	for i, r := range rows {
		out[i] = AuthorRow{Author: r.Author, Ebook: r.Ebook, Audiobook: r.Audiobook, SizeBytes: r.SizeBytes}
	}
	return out, next, err
}

// WorkRow is a work of an author with its units by format.
type WorkRow struct {
	domain.Work
	CoverURL string                           `json:"coverUrl,omitempty"`
	Units    map[domain.BookFormat]UnitStatus `json:"units"`
}

// Series is a series of an author's works, in reading order.
type Series struct {
	Name    string  `json:"name"`
	WorkIDs []int64 `json:"workIds"`
}

// AuthorDetail is an author with every live work.
type AuthorDetail struct {
	Author domain.Author `json:"author"`
	Works  []WorkRow     `json:"works"`
	Series []Series      `json:"series"`
}

// Detail answers an author with its works (by year), units and series.
func (s *Service) Detail(ctx context.Context, id int64) (AuthorDetail, error) {
	a, err := found(s.d.Repo.Author(ctx, id))
	if err != nil {
		return AuthorDetail{}, err
	}
	works, err := s.d.Repo.Works(ctx, id)
	if err != nil {
		return AuthorDetail{}, err
	}
	units, err := s.d.Repo.AuthorUnits(ctx, id)
	if err != nil {
		return AuthorDetail{}, err
	}
	d := AuthorDetail{Author: a, Works: []WorkRow{}}
	now := s.d.Now()
	for _, w := range works {
		if w.AliasOf != 0 {
			continue
		}
		row := WorkRow{Work: w, CoverURL: s.cover(w.CoverID), Units: map[domain.BookFormat]UnitStatus{}}
		for _, u := range units {
			if u.WorkID == w.ID {
				files, err := s.d.Files.FilesOf(ctx, u.Ref())
				if err != nil {
					return d, err
				}
				row.Units[u.Format] = StatusOf(QualityProfile(a, u.Format), w, u, files, now)
			}
		}
		d.Works = append(d.Works, row)
	}
	d.Series = SeriesOf(works)
	return d, nil
}

// SeriesOf groups works by series name (sorted by name), each in position
// order; a position that is not a number sorts after numbered ones.
func SeriesOf(works []domain.Work) []Series {
	by := map[string][]domain.Work{}
	for _, w := range works {
		if w.Series != "" && w.AliasOf == 0 {
			by[w.Series] = append(by[w.Series], w)
		}
	}
	out := []Series{}
	for name, ws := range by {
		slices.SortStableFunc(ws, func(a, b domain.Work) int { return cmp.Compare(position(a.SeriesPosition), position(b.SeriesPosition)) })
		s := Series{Name: name}
		for _, w := range ws {
			s.WorkIDs = append(s.WorkIDs, w.ID)
		}
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b Series) int { return cmp.Compare(a.Name, b.Name) })
	return out
}

func position(p string) float64 {
	v, err := strconv.ParseFloat(p, 64)
	if err != nil {
		return 1e9
	}
	return v
}

// WorkDetail is a work with its author, editions and units with files.
type WorkDetail struct {
	Work     domain.Work      `json:"work"`
	Author   domain.Author    `json:"author"`
	CoverURL string           `json:"coverUrl,omitempty"`
	Editions []domain.Edition `json:"editions"`
	Units    []UnitStatus     `json:"units"`
	Stale    bool             `json:"stale"`
}

// Work answers one work; editions are fetched when older than the cadence.
func (s *Service) Work(ctx context.Context, id int64) (WorkDetail, error) {
	eds, stale, err := s.EnsureEditions(ctx, id)
	if err != nil {
		return WorkDetail{}, err
	}
	w, err := found(s.d.Repo.Work(ctx, id))
	if err != nil {
		return WorkDetail{}, err
	}
	a, err := found(s.d.Repo.Author(ctx, w.AuthorID))
	if err != nil {
		return WorkDetail{}, err
	}
	units, err := s.d.Repo.Units(ctx, id)
	d := WorkDetail{Work: w, Author: a, CoverURL: s.cover(w.CoverID), Editions: nonNilEds(eds), Units: []UnitStatus{}, Stale: stale}
	for _, u := range units {
		st, ferr := s.unitWithFiles(ctx, a, w, u)
		err = cmp.Or(err, ferr)
		d.Units = append(d.Units, st)
	}
	return d, err
}

func nonNilEds(eds []domain.Edition) []domain.Edition {
	if eds == nil {
		return []domain.Edition{}
	}
	return eds
}

func (s *Service) unitWithFiles(ctx context.Context, a domain.Author, w domain.Work, u domain.BookUnit) (UnitStatus, error) {
	files, err := s.d.Files.FilesOf(ctx, u.Ref())
	if err != nil {
		return UnitStatus{}, err
	}
	links, err := s.d.Repo.UnitFiles(ctx, u.ID)
	part := map[int64]int{}
	for _, l := range links {
		part[l.FileID] = l.Part
	}
	st := StatusOf(QualityProfile(a, u.Format), w, u, files, s.d.Now())
	for _, f := range files {
		st.Files = append(st.Files, FileView{FileID: f.ID, Path: f.Path, Size: f.Size, Quality: qualityName(decide.QualityID(f.Quality)),
			Part: part[f.ID]})
	}
	return st, err
}

// cover is a work cover's address through the artwork link.
func (s *Service) cover(id string) string {
	md, err := s.metadata()
	if err != nil || id == "" {
		return ""
	}
	return s.d.Art.Of(domain.ArtPoster, md.CoverURL(id))
}

// Upcoming is one wanted unit coming out in a range.
type Upcoming struct {
	UnitID      int64             `json:"unitId"`
	WorkID      int64             `json:"workId"`
	AuthorID    int64             `json:"authorId"`
	Title       string            `json:"title"`
	Author      string            `json:"author"`
	Format      domain.BookFormat `json:"format"`
	PublishDate *time.Time        `json:"publishDate"`
}

// Upcoming lists the wanted units of works published in [from, to].
func (s *Service) Upcoming(ctx context.Context, from, to time.Time) ([]Upcoming, error) {
	views, err := s.d.Repo.Upcoming(ctx, from, to)
	out := make([]Upcoming, len(views))
	for i, v := range views {
		out[i] = Upcoming{UnitID: v.Unit.ID, WorkID: v.Work.ID, AuthorID: v.Author.ID, Title: v.Work.Title, Author: v.Author.Name,
			Format: v.Unit.Format, PublishDate: v.Work.PublishDate}
	}
	return out, err
}

// Item names a book item reference for events: an author, a work or a unit
// ("Author - Title"); an unknown one keeps its bare reference.
func (s *Service) Item(ctx context.Context, r domain.ItemRef) domain.EventItem {
	var it domain.EventItem
	var ok bool
	switch r.Variant {
	case domain.VariantAuthor:
		it, ok = s.authorItem(ctx, r.ID)
	case domain.VariantWork:
		it, ok = s.workItem(ctx, r.ID)
	default:
		it, ok = s.unitItem(ctx, r.ID)
	}
	if !ok {
		return domain.EventItem{Ref: r}
	}
	return it
}

func (s *Service) authorItem(ctx context.Context, id int64) (domain.EventItem, bool) {
	a, ok, err := s.d.Repo.Author(ctx, id)
	return a.EventItem(), err == nil && ok
}

func (s *Service) workItem(ctx context.Context, id int64) (domain.EventItem, bool) {
	w, ok, err := s.d.Repo.Work(ctx, id)
	if err != nil || !ok {
		return domain.EventItem{}, false
	}
	a, _, _ := s.d.Repo.Author(ctx, w.AuthorID)
	return w.EventItem(a.Name), true
}

func (s *Service) unitItem(ctx context.Context, id int64) (domain.EventItem, bool) {
	v, ok, err := s.d.Repo.UnitView(ctx, id)
	return UnitItem(v.Author, v.Work, v.Unit), err == nil && ok
}

// Unit answers one unit with its work and author.
func (s *Service) Unit(ctx context.Context, id int64) (store.UnitView, error) {
	return found(s.d.Repo.UnitView(ctx, id))
}
