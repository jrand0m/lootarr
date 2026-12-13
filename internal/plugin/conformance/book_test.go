// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package conformance

import (
	"context"
	"strconv"
	"testing"

	"github.com/jrand0m/lootarr/internal/plugin"
)

// memBooks is a book metadata fake with one author whose works span pages.
type memBooks struct {
	okTester
	endless bool                     // AuthorWorks never ends
	author  *plugin.BookAuthorRecord // what the author search answers, when set
	edition *plugin.BookEditionRecord
}

func (m memBooks) SearchAuthors(context.Context, string) ([]plugin.BookAuthorRecord, error) {
	if m.author != nil {
		return []plugin.BookAuthorRecord{*m.author}, nil
	}
	return []plugin.BookAuthorRecord{{ID: "OL1A", Name: "Ada Quill"}}, nil
}

func (memBooks) SearchWorks(context.Context, plugin.BookQuery) ([]plugin.BookWorkRecord, error) {
	return []plugin.BookWorkRecord{{ID: "OL1W", Title: "Glass Rivers"}}, nil
}

func (memBooks) Author(_ context.Context, id string) (plugin.BookAuthorRecord, error) {
	return plugin.BookAuthorRecord{ID: id, Name: "Ada Quill"}, nil
}

func (m memBooks) AuthorWorks(_ context.Context, _ string, cursor string) ([]plugin.BookWorkRecord, string, error) {
	n, _ := strconv.Atoi(cursor)
	if n >= 2 && !m.endless {
		return []plugin.BookWorkRecord{{ID: "OL3W", Title: "Last"}}, "", nil
	}
	return []plugin.BookWorkRecord{{ID: "OL" + strconv.Itoa(n) + "W", Title: "W"}}, strconv.Itoa(n + 1), nil
}

func (memBooks) Work(_ context.Context, id string) (plugin.BookWorkRecord, error) {
	return plugin.BookWorkRecord{ID: id, Title: "Glass Rivers"}, nil
}

func (memBooks) Editions(context.Context, string, int) ([]plugin.BookEditionRecord, error) {
	return []plugin.BookEditionRecord{{ID: "OL1M", WorkID: "OL1W"}}, nil
}

func (m memBooks) EditionByISBN(_ context.Context, isbn string) (plugin.BookEditionRecord, plugin.BookWorkRecord, error) {
	if isbn != "9780306406157" {
		return plugin.BookEditionRecord{}, plugin.BookWorkRecord{}, plugin.ErrNotFound
	}
	if m.edition != nil {
		return *m.edition, plugin.BookWorkRecord{ID: "OL1W", Title: "Glass Rivers"}, nil
	}
	return plugin.BookEditionRecord{ID: "OL1M", WorkID: "OL1W"}, plugin.BookWorkRecord{ID: "OL1W", Title: "Glass Rivers"}, nil
}

func (memBooks) CoverURL(id string) string { return "https://covers.example/" + id }

func TestBookMetadataCheck(t *testing.T) {
	BookMetadata(t, memBooks{}, BookCase{Author: "Ada Quill", ISBN: "9780306406157", UnknownISBN: "9780000000002"})
}

func TestBookMetadataCheckFindsEndlessPaging(t *testing.T) {
	c := Run("endless", func(t T) {
		BookMetadata(t, memBooks{endless: true}, BookCase{Author: "Ada Quill", ISBN: "9780306406157", UnknownISBN: "9780000000002"})
	})
	if c.Passed {
		t.Fatal("works paging that never ends must fail the check")
	}
	c = Run("unknown isbn found", func(t T) {
		BookMetadata(t, memBooks{}, BookCase{Author: "Ada Quill", ISBN: "9780306406157", UnknownISBN: "9780306406157"})
	})
	if c.Passed {
		t.Fatal("an unknown isbn that answers a record must fail the check")
	}
}

func TestBookMetadataCheckWantsIDsOnRecords(t *testing.T) {
	c := BookCase{Author: "Ada Quill", ISBN: "9780306406157", UnknownISBN: "9780000000002"}
	cases := map[string]memBooks{
		"author without id":   {author: &plugin.BookAuthorRecord{Name: "Ada Quill"}},
		"author without name": {author: &plugin.BookAuthorRecord{ID: "OL1A"}},
		"edition without id":  {edition: &plugin.BookEditionRecord{WorkID: "OL1W"}},
	}
	for name, m := range cases {
		if Run(name, func(t T) { BookMetadata(t, m, c) }).Passed {
			t.Errorf("%s must fail the check", name)
		}
	}
}
