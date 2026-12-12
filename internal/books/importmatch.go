// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package books

import (
	"cmp"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/jrand0m/lootarr/internal/booktag"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/music"
	"github.com/jrand0m/lootarr/internal/parse"
)

// PayloadFile is one file of a download with what it says about itself.
type PayloadFile struct {
	Rel      string           `json:"rel"`
	Size     int64            `json:"size"`
	Part     int              `json:"part"` // 0 = the only file
	Evidence booktag.Evidence `json:"evidence"`
}

// ImportTarget is the unit a download was grabbed for.
type ImportTarget struct {
	Author   domain.Author
	Work     domain.Work
	Unit     domain.BookUnit
	Editions []domain.Edition
	Name     string // the download's name
	// OtherWork finds the library work an ISBN belongs to.
	OtherWork func(isbn string) (workID int64, ok bool)
}

// Evidence kinds and blocked-import reasons.
const (
	EvidenceISBN  = "isbn"
	EvidenceTags  = "tags"
	EvidenceNames = "names"

	ReasonLowConfidence = "low-confidence"
	ReasonDifferentBook = "different-book"
	ReasonNoFiles       = "no-files"
)

// Confidences of each kind of evidence; AutoImport is the least that
// imports without the owner.
const (
	confISBN   = 1.0
	confTags   = 0.9
	confNames  = 0.8
	confLow    = 0.3
	AutoImport = confNames
)

// Match is how a payload matches its unit.
type Match struct {
	Files      []PayloadFile `json:"files"` // the unit's files in part order
	Confidence float64       `json:"confidence"`
	EditionID  int64         `json:"editionId,omitempty"`
	Evidence   string        `json:"evidence,omitempty"`
	Reason     string        `json:"reason,omitempty"`
}

// Accepted reports whether the match imports on its own.
func (m Match) Accepted() bool { return m.Reason == "" && m.Confidence >= AutoImport }

// MatchPayload matches a payload to its unit by the strongest evidence
// first: an ISBN of one of the work's editions (an ISBN of another library
// work marks a different book), then the file tags, then the names.
func MatchPayload(t ImportTarget, files []PayloadFile) Match {
	m := Match{Files: unitFiles(t.Unit.Format, files)}
	switch {
	case len(m.Files) == 0:
		m.Reason = ReasonNoFiles
	case byISBN(t, m.Files, &m):
	case slices.ContainsFunc(m.Files, func(f PayloadFile) bool { return tagsName(t, f.Evidence) }):
		m.Confidence, m.Evidence = confTags, EvidenceTags
	case slices.ContainsFunc(names(t.Name, m.Files), func(n string) bool { return Matches(t.Author, t.Work, t.Editions, parse.ParseBook(n)) }):
		m.Confidence, m.Evidence = confNames, EvidenceNames
	default:
		m.Confidence, m.Reason = confLow, ReasonLowConfidence
	}
	return m
}

// byISBN decides by the files' ISBNs; false when none is known.
func byISBN(t ImportTarget, files []PayloadFile, m *Match) bool {
	other := false
	for _, f := range files {
		for _, isbn := range f.Evidence.ISBNs {
			if i := slices.IndexFunc(t.Editions, func(e domain.Edition) bool { return e.ISBN13 == isbn }); i >= 0 {
				m.Confidence, m.Evidence, m.EditionID = confISBN, EvidenceISBN, t.Editions[i].ID
				return true
			}
			if t.OtherWork != nil {
				id, ok := t.OtherWork(isbn)
				other = other || ok && id != t.Work.ID
			}
		}
	}
	if other {
		m.Evidence, m.Reason = EvidenceISBN, ReasonDifferentBook
	}
	return other
}

// tagsName reports whether a file's tags name the work (an audio file by
// its album) and do not name another author.
func tagsName(t ImportTarget, ev booktag.Evidence) bool {
	title := ev.Title
	if ev.Source == booktag.SourceAudio && ev.Album != "" {
		title = ev.Album
	}
	if title == "" || ev.Author != "" && !music.SameName(ev.Author, t.Author.Name) {
		return false
	}
	return slices.ContainsFunc(Titles(t.Work), func(w string) bool { return music.SameName(title, w) })
}

// names are the names a payload goes by: the download's, and each file's
// path read as "folder - file".
func names(download string, files []PayloadFile) []string {
	out := []string{download}
	for _, f := range files {
		rel := strings.TrimSuffix(filepath.ToSlash(f.Rel), filepath.Ext(f.Rel))
		out = append(out, strings.ReplaceAll(rel, "/", " - "))
	}
	return out
}

// ebookPreference orders an ebook payload's files: one file is imported.
var ebookPreference = []string{".epub", ".azw3", ".azw", ".mobi", ".pdf"}

// unitFiles keeps the payload files of the unit's format in part order; an
// ebook keeps its most wanted file only.
func unitFiles(f domain.BookFormat, files []PayloadFile) []PayloadFile {
	var out []PayloadFile
	for _, p := range files {
		if IsFormat(p.Rel, f) {
			out = append(out, p)
		}
	}
	if f == domain.FormatEbook && len(out) > 1 {
		rank := func(p PayloadFile) int { return slices.Index(ebookPreference, strings.ToLower(filepath.Ext(p.Rel))) }
		out = []PayloadFile{slices.MinFunc(out, func(a, b PayloadFile) int {
			return cmp.Or(cmp.Compare(rank(a), rank(b)), strings.Compare(a.Rel, b.Rel))
		})}
	}
	return OrderParts(out)
}

var leadingNumber = regexp.MustCompile(`\d+`)

// OrderParts orders an audiobook's files and numbers them from 1 (a single
// file is part 0): by disc and track tags when every file has them, else by
// the numbers in the folder and file names, ties by name.
func OrderParts(files []PayloadFile) []PayloadFile {
	out := slices.Clone(files)
	tagged := !slices.ContainsFunc(out, func(f PayloadFile) bool { return f.Evidence.Track == 0 })
	slices.SortStableFunc(out, func(a, b PayloadFile) int {
		if tagged {
			return cmp.Or(cmp.Compare(a.Evidence.Disc, b.Evidence.Disc), cmp.Compare(a.Evidence.Track, b.Evidence.Track), strings.Compare(a.Rel, b.Rel))
		}
		return cmp.Or(slices.Compare(numbers(a.Rel), numbers(b.Rel)), strings.Compare(a.Rel, b.Rel))
	})
	return Numbered(out)
}

// Numbered numbers files in their given order from 1 (a single file is
// part 0).
func Numbered(files []PayloadFile) []PayloadFile {
	out := slices.Clone(files)
	for i := range out {
		out[i].Part = i + 1
	}
	if len(out) == 1 {
		out[0].Part = 0
	}
	return out
}

// numbers is the first number of each path element, folder first; an
// element without one counts as 0.
func numbers(rel string) []int {
	parts := strings.Split(filepath.ToSlash(strings.TrimSuffix(rel, filepath.Ext(rel))), "/")
	out := make([]int, len(parts))
	for i, p := range parts {
		out[i], _ = strconv.Atoi(leadingNumber.FindString(p))
	}
	return out
}

// PartWidth is the digits a part number is written with for n parts.
func PartWidth(n int) int { return len(strconv.Itoa(max(n, 1))) }
