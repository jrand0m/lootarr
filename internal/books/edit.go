// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package books

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/parse"
	"github.com/jrand0m/lootarr/internal/store"
)

// TagEdit adds and removes tags.
type TagEdit struct {
	Add    []string `json:"add"`
	Remove []string `json:"remove"`
}

// Patch edits one or many authors; nil fields stay.
type Patch struct {
	EbookProfile     *string  `json:"ebookProfile"`
	AudiobookProfile *string  `json:"audiobookProfile"`
	MetadataProfile  *string  `json:"metadataProfile"`
	Monitored        *bool    `json:"monitored"`
	NewWorks         *string  `json:"newWorks"`
	Tags             *TagEdit `json:"tags"`
}

// ApplyPatch validates and applies a patch to an author (pure apart from
// the profile checks it is given); it names the changed fields.
func ApplyPatch(a *domain.Author, p Patch, metadataKnown func(string) bool) ([]string, error) {
	var changed []string
	err := errors.Join(
		setField(&changed, "ebookProfile", &a.EbookProfile, p.EbookProfile, func(k string) bool { return ProfileServes(k, domain.FormatEbook) },
			" is not an ebook quality profile"),
		setField(&changed, "audiobookProfile", &a.AudiobookProfile, p.AudiobookProfile, func(k string) bool { return ProfileServes(k, domain.FormatAudiobook) },
			" is not an audiobook quality profile"),
		setField(&changed, "metadataProfile", &a.MetadataProfile, p.MetadataProfile, metadataKnown, " is not a metadata profile"),
		setNewWorks(&changed, a, p.NewWorks))
	if err != nil {
		return nil, err
	}
	if p.Monitored != nil && *p.Monitored != a.Monitored {
		a.Monitored, changed = *p.Monitored, append(changed, "monitored")
	}
	if p.Tags != nil && editTags(a, *p.Tags) {
		changed = append(changed, "tags")
	}
	return changed, nil
}

// setField sets a profile key that ok accepts and names it in changed when
// it differs.
func setField(changed *[]string, name string, dst, v *string, ok func(string) bool, msg string) error {
	if v == nil || *v == *dst {
		return nil
	}
	if !ok(*v) {
		return FieldError{Field: name, Msg: *v + msg}
	}
	*dst = *v
	*changed = append(*changed, name)
	return nil
}

// setNewWorks sets what happens to new works when the mode differs.
func setNewWorks(changed *[]string, a *domain.Author, v *string) error {
	if v == nil || domain.NewWorksMode(*v) == a.NewWorks {
		return nil
	}
	mode, err := domain.ParseNewWorksMode(*v)
	if err != nil {
		return FieldError{Field: "newWorks", Msg: err.Error()}
	}
	a.NewWorks, *changed = mode, append(*changed, "newWorks")
	return nil
}

// editTags applies a tag edit; it reports whether the tags changed.
func editTags(a *domain.Author, e TagEdit) bool {
	before := slices.Clone(a.Tags)
	for _, t := range e.Add {
		if t = strings.TrimSpace(t); t != "" && !slices.Contains(a.Tags, t) {
			a.Tags = append(a.Tags, t)
		}
	}
	a.Tags = slices.DeleteFunc(a.Tags, func(t string) bool { return slices.Contains(e.Remove, t) })
	return !slices.Equal(before, a.Tags)
}

// Edit applies one patch to each author and publishes item.updated for
// each changed one; it answers how many changed. A bad patch changes none.
func (s *Service) Edit(ctx context.Context, ids []int64, p Patch) (int, error) {
	known := func(k string) bool {
		_, ok, err := s.d.Repo.MetadataProfile(ctx, k)
		return ok && err == nil
	}
	var authors []domain.Author
	var changes [][]string
	for _, id := range ids {
		a, err := found(s.d.Repo.Author(ctx, id))
		if err != nil {
			return 0, err
		}
		changed, err := ApplyPatch(&a, p, known)
		if err != nil {
			return 0, err
		}
		if len(changed) > 0 {
			authors, changes = append(authors, a), append(changes, changed)
		}
	}
	for i, a := range authors {
		if err := s.d.Repo.UpdateAuthor(ctx, a); err != nil {
			return i, err
		}
		s.publish(ctx, domain.EvItemUpdated, "user", []domain.EventItem{a.EventItem()}, domain.ItemEventData{Monitored: a.Monitored,
			Changed: changes[i]})
	}
	return len(authors), nil
}

// Delete removes an author with its works and units; its files stay on
// disk unless deleteFiles (an active-mode owner action carried out by the
// library through item.deleted).
func (s *Service) Delete(ctx context.Context, id int64, deleteFiles bool) error {
	if deleteFiles {
		if err := domain.MayTouchFiles(domain.KindBook, s.d.Modes, s.d.Storage); err != nil {
			return err
		}
	}
	a, err := found(s.d.Repo.Author(ctx, id))
	if err != nil {
		return err
	}
	items, err := s.fileItems(ctx, a)
	if err != nil {
		return err
	}
	if err := s.d.Repo.DeleteAuthor(ctx, id); err != nil {
		return err
	}
	s.publish(ctx, domain.EvItemDeleted, "user", items, domain.ItemEventData{Path: a.Path, Monitored: a.Monitored, FilesDeleted: deleteFiles})
	return nil
}

// fileItems are the author plus every unit that has a file.
func (s *Service) fileItems(ctx context.Context, a domain.Author) ([]domain.EventItem, error) {
	items := []domain.EventItem{a.EventItem()}
	units, err := s.d.Repo.AuthorUnits(ctx, a.ID)
	for _, u := range units {
		files, ferr := s.d.Files.FilesOf(ctx, u.Ref())
		err = errors.Join(err, ferr)
		if len(files) > 0 {
			items = append(items, domain.EventItem{Ref: u.Ref(), Title: a.Name, Tags: a.Tags})
		}
	}
	return items, err
}

// SetMonitored monitors or unmonitors units by hand (pinned to the owner so
// profile changes leave them) and publishes item.updated for each changed.
func (s *Service) SetMonitored(ctx context.Context, ids []int64, on bool) (int, error) {
	n, err := s.d.Repo.SetUnitsMonitored(ctx, ids, on, domain.PinOwner)
	if err != nil {
		return n, err
	}
	var items []domain.EventItem
	for _, id := range ids {
		if v, ok, err := s.d.Repo.UnitView(ctx, id); err == nil && ok {
			items = append(items, UnitItem(v.Author, v.Work, v.Unit))
		}
	}
	if n > 0 {
		s.publish(ctx, domain.EvItemUpdated, "user", items, domain.ItemEventData{Monitored: on, Changed: []string{"monitored"}})
	}
	return n, nil
}

// SetFormats sets which formats of a work are wanted.
func (s *Service) SetFormats(ctx context.Context, workID int64, formats map[domain.BookFormat]bool) (WorkDetail, error) {
	w, err := found(s.d.Repo.Work(ctx, workID))
	if err != nil {
		return WorkDetail{}, err
	}
	for f := range formats {
		if _, err := domain.ParseBookFormat(string(f)); err != nil {
			return WorkDetail{}, FieldError{Field: "formats", Msg: err.Error()}
		}
	}
	if err := s.d.Repo.SetWanted(ctx, workID, formats); err != nil {
		return WorkDetail{}, err
	}
	a, err := found(s.d.Repo.Author(ctx, w.AuthorID))
	if err != nil {
		return WorkDetail{}, err
	}
	s.publish(ctx, domain.EvItemUpdated, "user", []domain.EventItem{w.EventItem(a.Name)}, domain.ItemEventData{Changed: []string{"formats"}})
	return s.Work(ctx, workID)
}

// LocalWork is a work the provider does not list, added by hand.
type LocalWork struct {
	Title          string   `json:"title"`
	FirstYear      int      `json:"firstYear"`
	Series         string   `json:"series"`
	SeriesPosition string   `json:"seriesPosition"`
	Formats        []string `json:"formats"`
}

// AddLocalWork adds a work by hand to an author, monitored in the chosen
// formats.
func (s *Service) AddLocalWork(ctx context.Context, authorID int64, lw LocalWork) (domain.Work, error) {
	a, err := found(s.d.Repo.Author(ctx, authorID))
	if err != nil {
		return domain.Work{}, err
	}
	if strings.TrimSpace(lw.Title) == "" {
		return domain.Work{}, FieldError{Field: "title", Msg: "a title is required"}
	}
	formats, err := parseFormats(lw.Formats)
	if err != nil {
		return domain.Work{}, err
	}
	w := domain.Work{AuthorID: a.ID, Local: true, Title: strings.TrimSpace(lw.Title), SortTitle: SortTitle(lw.Title), FirstYear: lw.FirstYear,
		Series: lw.Series, SeriesPosition: lw.SeriesPosition}
	w, err = s.d.Repo.AddLocalWork(ctx, store.NewWork{Work: w, Units: UnitsFor(formats, true)})
	if err != nil {
		return w, err
	}
	s.publish(ctx, domain.EvItemUpdated, "user", []domain.EventItem{a.EventItem()}, domain.ItemEventData{Changed: []string{"works"},
		Monitored: a.Monitored})
	return w, nil
}

// Merge folds one work into another of the same author (a duplicate the
// provider lists twice): units, files and editions move, the source stays
// as an alias so refreshes never bring it back.
func (s *Service) Merge(ctx context.Context, from, into int64) (WorkDetail, error) {
	src, err := found(s.d.Repo.Work(ctx, from))
	if err != nil {
		return WorkDetail{}, err
	}
	dst, err := found(s.d.Repo.Work(ctx, into))
	if err != nil {
		return WorkDetail{}, FieldError{Field: "into", Msg: "no such work"}
	}
	if src.ID == dst.ID || src.AuthorID != dst.AuthorID || dst.AliasOf != 0 {
		return WorkDetail{}, FieldError{Field: "into", Msg: "merge into another live work of the same author"}
	}
	if err := s.d.Repo.MergeWork(ctx, from, into); err != nil {
		return WorkDetail{}, err
	}
	if a, ok, err := s.d.Repo.Author(ctx, dst.AuthorID); err == nil && ok {
		s.publish(ctx, domain.EvItemUpdated, "user", []domain.EventItem{dst.EventItem(a.Name)}, domain.ItemEventData{Reason: "merged", Changed: []string{"works"}})
	}
	return s.Work(ctx, into)
}

// EditionInput is an edition added by hand.
type EditionInput struct {
	Format      string     `json:"format"`
	ISBN        string     `json:"isbn"`
	Language    string     `json:"language"`
	Publisher   string     `json:"publisher"`
	PublishDate *time.Time `json:"publishDate"`
	Pages       int        `json:"pages"`
	DurationSec int        `json:"durationSec"`
	Narrator    string     `json:"narrator"`
}

// AddEdition records an edition by hand.
func (s *Service) AddEdition(ctx context.Context, workID int64, in EditionInput) (domain.Edition, error) {
	e := domain.Edition{WorkID: workID, Local: true, Language: in.Language, Publisher: in.Publisher, PublishDate: in.PublishDate,
		Pages: in.Pages, DurationSec: in.DurationSec, Narrator: in.Narrator}
	if _, err := found(s.d.Repo.Work(ctx, workID)); err != nil {
		return e, err
	}
	if in.Format != "" {
		f, err := domain.ParseBookFormat(in.Format)
		if err != nil {
			return e, FieldError{Field: "format", Msg: err.Error()}
		}
		e.Format = f
	}
	if in.ISBN != "" {
		d, ok := parse.ValidISBN(in.ISBN)
		if !ok {
			return e, FieldError{Field: "isbn", Msg: "not a valid ISBN-10 or ISBN-13"}
		}
		e.ISBN13 = parse.ISBN13(d)
		if len(d) == 10 {
			e.ISBN10 = d
		}
	}
	return s.d.Repo.AddEdition(ctx, e)
}
