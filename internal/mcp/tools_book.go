// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package mcp

import (
	"context"

	"github.com/jrand0m/lootarr/internal/books"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/store"
)

// Books is the book library the assistant requests books from.
type Books interface {
	AddWork(ctx context.Context, req books.AddWorkRequest) (books.WorkDetail, bool, error)
	Unit(ctx context.Context, id int64) (store.UnitView, error)
	SetMonitored(ctx context.Context, ids []int64, on bool) (int, error)
}

// booksOf answers the running book library, or the mode refusal while
// books are off.
func (s *Service) booksOf() (Books, error) {
	if err := s.usable(domain.KindBook); err != nil {
		return nil, err
	}
	if s.d.Books != nil {
		if b := s.d.Books(); b != nil {
			return b, nil
		}
	}
	return nil, domain.ModeError{Kind: domain.KindBook, Mode: domain.ModeDisabled}
}

// targetKind is the kind of a request target: books are followed by unit,
// the other kinds as kindArg allows them.
func (s *Service) targetKind(kind string) (domain.MediaKind, error) {
	if kind == string(domain.KindBook) {
		_, err := s.booksOf()
		return domain.KindBook, err
	}
	return s.kindArg(kind)
}

func findBook(_ context.Context, t target) (target, error) {
	return t, invalidArg("id", "give the book unit id (from request_book)")
}

type bookRequest struct {
	ISBN          string `json:"isbn"`
	OpenLibraryID string `json:"openLibraryId"`
	Format        string `json:"format"`
}

// bookFormats maps the format argument (default ebook).
var bookFormats = map[string][]string{"": {"ebook"}, "ebook": {"ebook"}, "audiobook": {"audiobook"}, "both": {"ebook", "audiobook"}}

// requestBook adds the work with its author (following no new works) in
// the first book root folder with the shipped profiles, wants the asked
// formats and searches right away; asking again answers the request.
func (s *Service) requestBook(ctx context.Context, in bookRequest) (Result, error) {
	b, err := s.booksOf()
	if err != nil {
		return Result{}, err
	}
	if in.ISBN == "" && in.OpenLibraryID == "" {
		return Result{}, invalidArg("isbn", "give an isbn or an openLibraryId")
	}
	formats, ok := bookFormats[in.Format]
	if !ok {
		return Result{}, invalidArg("format", "must be ebook, audiobook or both")
	}
	d, created, err := b.AddWork(ctx, books.AddWorkRequest{ISBN: in.ISBN, OLID: in.OpenLibraryID, Formats: formats,
		EbookProfile: string(domain.FormatEbook), AudiobookProfile: string(domain.FormatAudiobook), MetadataProfile: "standard", SearchNow: true})
	if err != nil {
		return Result{}, err
	}
	t := target{Kind: string(domain.KindBook)}
	for _, u := range d.Units {
		if u.Format == domain.BookFormat(formats[len(formats)-1]) {
			t.ID = u.UnitID
		}
	}
	return s.requested(ctx, domain.KindBook, t, created)
}

func (s *Service) bookStatus(ctx context.Context, t target) (Status, []domain.ItemRef, error) {
	b, err := s.booksOf()
	if err != nil {
		return Status{}, nil, err
	}
	v, err := b.Unit(ctx, t.ID)
	if err != nil {
		return Status{}, nil, err
	}
	st := Status{ID: v.Unit.ID, Title: books.UnitItem(v.Author, v.Work, v.Unit).Title, Monitored: v.Author.Monitored && v.Unit.Monitored}
	if v.Unit.Wanted {
		st.Wanted = 1
	}
	if st.Files, err = s.filePaths(ctx, v.Unit.Ref()); err != nil {
		return st, nil, err
	}
	st.Have = min(len(st.Files), 1)
	st.LastSearch, err = s.lastSearch(ctx, domain.ItemRef{Kind: domain.KindBook, ID: v.Unit.ID})
	return st, []domain.ItemRef{v.Unit.Ref()}, err
}

func (s *Service) setBookMonitored(ctx context.Context, id int64, on bool) error {
	b, err := s.booksOf()
	if err == nil {
		_, err = b.SetMonitored(ctx, []int64{id}, on)
	}
	return err
}
