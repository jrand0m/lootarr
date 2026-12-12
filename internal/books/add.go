// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package books

import (
	"cmp"
	"context"
	"errors"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/naming"
	"github.com/jrand0m/lootarr/internal/parse"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
)

// AuthorHit is a provider author, marked when it is in the library.
type AuthorHit struct {
	plugin.BookAuthorRecord
	LibraryID int64 `json:"libraryId"`
}

// WorkHit is a provider work, marked when it is in the library; an ISBN
// lookup carries the edition it found.
type WorkHit struct {
	plugin.BookWorkRecord
	LibraryID  int64                     `json:"libraryId"`
	AuthorName string                    `json:"authorName"`
	CoverURL   string                    `json:"coverUrl,omitempty"`
	Edition    *plugin.BookEditionRecord `json:"edition,omitempty"`
}

// LookupResult answers a lookup term.
type LookupResult struct {
	Authors []AuthorHit `json:"authors"`
	Works   []WorkHit   `json:"works"`
}

var (
	isbnLike = regexp.MustCompile(`^[0-9Xx -]{10,17}$`)
	olIDRe   = regexp.MustCompile(`^OL[0-9]+[AWM]$`)
)

// Lookup searches the provider: a name or title answers authors and works;
// "isbn:<n>" or a bare ISBN answers the one work with its edition; "ol:<id>"
// looks up one author or work.
func (s *Service) Lookup(ctx context.Context, term string) (LookupResult, error) {
	md, err := s.metadata()
	if err != nil {
		return LookupResult{}, err
	}
	term = strings.TrimSpace(term)
	res, err := s.find(ctx, md, term)
	if errors.Is(err, plugin.ErrNotFound) {
		return LookupResult{Authors: []AuthorHit{}, Works: []WorkHit{}}, nil
	}
	if err != nil {
		return res, err
	}
	s.mark(ctx, md, &res)
	return res, nil
}

func (s *Service) find(ctx context.Context, md plugin.BookMetadata, term string) (LookupResult, error) {
	res := LookupResult{Authors: []AuthorHit{}, Works: []WorkHit{}}
	if id, ok := strings.CutPrefix(term, "ol:"); ok {
		return res, findOL(ctx, md, strings.TrimSpace(id), &res)
	}
	if isbn, ok := strings.CutPrefix(term, "isbn:"); ok || isbnLike.MatchString(term) {
		return res, findISBN(ctx, md, strings.TrimSpace(isbn), &res)
	}
	authors, err := md.SearchAuthors(ctx, term)
	if err != nil {
		return res, err
	}
	works, err := md.SearchWorks(ctx, plugin.BookQuery{Text: term})
	for _, a := range authors {
		res.Authors = append(res.Authors, AuthorHit{BookAuthorRecord: a})
	}
	for _, w := range works {
		res.Works = append(res.Works, WorkHit{BookWorkRecord: w})
	}
	return res, err
}

func findOL(ctx context.Context, md plugin.BookMetadata, id string, res *LookupResult) error {
	if !olIDRe.MatchString(id) {
		return FieldError{Field: "term", Msg: "an Open Library id looks like OL123A (author) or OL123W (work)"}
	}
	if strings.HasSuffix(id, "A") {
		a, err := md.Author(ctx, id)
		res.Authors = append(res.Authors, AuthorHit{BookAuthorRecord: a})
		return err
	}
	w, err := md.Work(ctx, id)
	res.Works = append(res.Works, WorkHit{BookWorkRecord: w})
	return err
}

func findISBN(ctx context.Context, md plugin.BookMetadata, raw string, res *LookupResult) error {
	isbn, ok := parse.ValidISBN(raw)
	if !ok {
		return FieldError{Field: "term", Msg: raw + " is not a valid ISBN-10 or ISBN-13"}
	}
	ed, w, err := md.EditionByISBN(ctx, isbn)
	res.Works = append(res.Works, WorkHit{BookWorkRecord: w, Edition: &ed})
	return err
}

// mark fills library ids, author names of works and cover addresses.
func (s *Service) mark(ctx context.Context, md plugin.BookMetadata, res *LookupResult) {
	for i, a := range res.Authors {
		if have, ok, err := s.d.Repo.AuthorByOLID(ctx, a.ID); err == nil && ok {
			res.Authors[i].LibraryID = have.ID
		}
	}
	for i, w := range res.Works {
		if have, ok, err := s.d.Repo.WorkByOLID(ctx, w.ID); err == nil && ok {
			res.Works[i].LibraryID = have.ID
		}
		if len(w.AuthorNames) > 0 {
			res.Works[i].AuthorName = w.AuthorNames[0]
		}
		res.Works[i].CoverURL = s.d.Art.Of(domain.ArtPoster, md.CoverURL(w.CoverID))
	}
}

// AddAuthorRequest adds one author by Open Library id.
type AddAuthorRequest struct {
	OLID             string   `json:"olId"`
	RootFolder       string   `json:"rootFolder"`
	EbookProfile     string   `json:"ebookProfile"`
	AudiobookProfile string   `json:"audiobookProfile"`
	MetadataProfile  string   `json:"metadataProfile"`
	Formats          []string `json:"formats"`
	Monitor          string   `json:"monitor"`
	Selected         []string `json:"selected"`
	NewWorks         string   `json:"newWorks"`
	Tags             []string `json:"tags"`
	SearchNow        bool     `json:"searchNow"`
}

// settings is a validated add request.
type settings struct {
	author   domain.Author
	formats  []domain.BookFormat
	monitor  domain.BookMonitor
	profile  domain.BookMetadataProfile
	selected map[string]bool
}

// AddAuthor fetches the author with every work (the cached record when the
// provider is down), applies the monitoring choice through the metadata
// profile, stores the works and their units in the chosen formats and
// publishes item.added (with searchNow). A known Open Library id returns the
// stored author unchanged with created=false.
func (s *Service) AddAuthor(ctx context.Context, req AddAuthorRequest) (domain.Author, bool, error) {
	if have, ok, err := s.d.Repo.AuthorByOLID(ctx, strings.TrimSpace(req.OLID)); err != nil || ok {
		return have, false, err
	}
	set, err := s.prepare(ctx, req)
	if err != nil {
		return domain.Author{}, false, err
	}
	b, err := s.fetchAuthor(ctx, set.author.OLID)
	if err != nil {
		return domain.Author{}, false, err
	}
	a := set.author
	applyAuthor(&a, b.Author, s.d.Naming())
	now := s.d.Now()
	var works []store.NewWork
	for _, m := range MergeWorks(a.OLID, nil, b.Works) {
		on := ApplyMonitor(set.monitor, set.profile, m.Work, set.selected, now)
		works = append(works, store.NewWork{Work: m.Work, Units: UnitsFor(set.formats, on)})
	}
	a, created, err := s.d.Repo.AddAuthor(ctx, a, works)
	if err != nil || !created {
		return a, false, err
	}
	s.logErr("schedule refresh", s.d.Repo.MarkRefreshed(ctx, a.ID, now, s.nextRefresh(a.ID, now)), "author", a.ID)
	s.afterAdd(ctx, a, req.SearchNow)
	return a, true, nil
}

func applyAuthor(a *domain.Author, r plugin.BookAuthorRecord, sch naming.Scheme) {
	a.OLID, a.Name, a.SortName = r.ID, r.Name, r.SortName
	if a.SortName == "" {
		a.SortName = r.Name
	}
	a.Path = filepath.Join(a.RootFolder, sch.FolderName(naming.Values{AuthorName: a.Name}, naming.DefaultAuthorFolder))
}

// afterAdd marks the author's units already out as available (the search
// on add covers them) and publishes item.added.
func (s *Service) afterAdd(ctx context.Context, a domain.Author, searchNow bool) {
	works, err := s.d.Repo.Works(ctx, a.ID)
	s.logErr("list works", err)
	units, err := s.d.Repo.AuthorUnits(ctx, a.ID)
	s.logErr("list units", err)
	s.logErr("mark published units", s.d.Repo.MarkAvailable(ctx, PublishedUnits(works, units, s.d.Now())))
	s.publish(ctx, domain.EvItemAdded, "user", []domain.EventItem{a.EventItem()}, domain.ItemEventData{Path: a.Path, Monitored: a.Monitored,
		SearchNow: searchNow})
}

func (s *Service) prepare(ctx context.Context, req AddAuthorRequest) (settings, error) {
	set := settings{author: domain.Author{OLID: strings.TrimSpace(req.OLID), EbookProfile: req.EbookProfile,
		AudiobookProfile: req.AudiobookProfile, MetadataProfile: req.MetadataProfile, Monitored: true, Tags: append([]string{}, req.Tags...),
		AddedAt: s.d.Now().UTC()}, selected: map[string]bool{}}
	if !olIDRe.MatchString(set.author.OLID) || !strings.HasSuffix(set.author.OLID, "A") {
		return set, FieldError{Field: "olId", Msg: "an Open Library author id such as OL123A is required"}
	}
	var err error
	if set.monitor, err = domain.ParseBookMonitor(req.Monitor); err != nil {
		return set, FieldError{Field: "monitor", Msg: err.Error()}
	}
	if set.author.NewWorks, err = domain.ParseNewWorksMode(req.NewWorks); err != nil {
		return set, FieldError{Field: "newWorks", Msg: err.Error()}
	}
	for _, id := range req.Selected {
		set.selected[id] = true
	}
	if set.formats, err = parseFormats(req.Formats); err != nil {
		return set, err
	}
	if set.profile, err = s.checkProfiles(ctx, &set.author); err != nil {
		return set, err
	}
	set.author.RootFolder, err = s.rootFolder(req.RootFolder)
	return set, err
}

func parseFormats(in []string) ([]domain.BookFormat, error) {
	var out []domain.BookFormat
	for _, f := range domain.BookFormats {
		for _, s := range in {
			if _, err := domain.ParseBookFormat(s); err != nil {
				return nil, FieldError{Field: "formats", Msg: err.Error()}
			}
			if s == string(f) {
				out = append(out, f)
				break
			}
		}
	}
	if len(out) == 0 {
		return nil, FieldError{Field: "formats", Msg: "choose at least one format: ebook or audiobook"}
	}
	return out, nil
}

// checkProfiles fills default profile keys and checks that each quality
// profile serves its format and the metadata profile exists.
func (s *Service) checkProfiles(ctx context.Context, a *domain.Author) (domain.BookMetadataProfile, error) {
	a.EbookProfile = cmp.Or(a.EbookProfile, string(domain.FormatEbook))
	a.AudiobookProfile = cmp.Or(a.AudiobookProfile, string(domain.FormatAudiobook))
	a.MetadataProfile = cmp.Or(a.MetadataProfile, "standard")
	for field, f := range map[string]domain.BookFormat{"ebookProfile": domain.FormatEbook, "audiobookProfile": domain.FormatAudiobook} {
		if !ProfileServes(a.ProfileFor(f), f) {
			return domain.BookMetadataProfile{}, FieldError{Field: field, Msg: a.ProfileFor(f) + " is not a quality profile for " + string(f) + "s"}
		}
	}
	p, err := found(s.d.Repo.MetadataProfile(ctx, a.MetadataProfile))
	if errors.Is(err, ErrNotFound) {
		return p, FieldError{Field: "metadataProfile", Msg: "unknown metadata profile " + a.MetadataProfile}
	}
	return p, err
}

// ProfileServes reports whether a book quality profile is on a format's ladder.
func ProfileServes(key string, f domain.BookFormat) bool {
	p, ok := decide.Lookup(domain.KindBook, key)
	return ok && decide.FamilyOf(p.Spec().Cutoff) == decide.Family(f)
}

// QualityProfile is the author's quality profile of a format (the shipped
// one of that format when the key is gone).
func QualityProfile(a domain.Author, f domain.BookFormat) decide.QualityProfile {
	if p, ok := decide.Lookup(domain.KindBook, a.ProfileFor(f)); ok && ProfileServes(p.Key(), f) {
		return p
	}
	p, _ := decide.Lookup(domain.KindBook, string(f))
	return p
}

// authorBundle is an author with every work, as cached.
type authorBundle struct {
	Author plugin.BookAuthorRecord `json:"author"`
	Works  []plugin.BookWorkRecord `json:"works"`
}

// fetchAuthor reads an author with every work from the provider and caches
// it; when the provider is down (or none is configured) the cached record
// answers.
func (s *Service) fetchAuthor(ctx context.Context, olid string) (authorBundle, error) {
	var b authorBundle
	md, err := s.metadata()
	if err == nil {
		if b, err = fetchBundle(ctx, md, olid); err == nil {
			s.remember(ctx, "author:"+olid, b.Author.Name, b)
			return b, nil
		}
	}
	if errors.Is(err, plugin.ErrNotFound) {
		return b, ErrNotFound
	}
	if s.cached(ctx, "author:"+olid, &b) {
		return b, nil
	}
	return b, err
}

func fetchBundle(ctx context.Context, md plugin.BookMetadata, olid string) (authorBundle, error) {
	a, err := md.Author(ctx, olid)
	if err != nil {
		return authorBundle{}, err
	}
	b := authorBundle{Author: a}
	for cursor := ""; ; {
		page, next, err := md.AuthorWorks(ctx, olid, cursor)
		if err != nil {
			return b, err
		}
		b.Works = append(b.Works, page...)
		if next == "" {
			return b, nil
		}
		cursor = next
	}
}
