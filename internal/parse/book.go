// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package parse

import (
	"regexp"
	"strconv"
	"strings"
)

// BookFamily is the format family a book release names.
type BookFamily string

const (
	BookEbook     BookFamily = "ebook"
	BookAudiobook BookFamily = "audiobook"
)

// BookContainer is the file format a book release names.
type BookContainer string

const (
	ContainerEPUB BookContainer = "epub"
	ContainerAZW3 BookContainer = "azw3"
	ContainerMOBI BookContainer = "mobi"
	ContainerPDF  BookContainer = "pdf"
	ContainerM4B  BookContainer = "m4b" // AAC audio, M4B or M4A
	ContainerMP3  BookContainer = "mp3"
	ContainerFLAC BookContainer = "flac"
)

// BookRelease is what a book release title says; every attribute is either
// stated (Known) or unknown.
type BookRelease struct {
	Author     string               `json:"author"`
	Title      string               `json:"title"`
	Year       Field[int]           `json:"year"`
	Container  Field[BookContainer] `json:"container"`
	Family     Field[BookFamily]    `json:"family"`
	Bitrate    Field[int]           `json:"bitrate"` // kbps
	ISBN       Field[string]        `json:"isbn"`    // digits, checksum verified
	Retail     bool                 `json:"retail"`
	Collection bool                 `json:"collection"`
	Group      Field[string]        `json:"group"`
}

var (
	containerRules = []struct {
		re *regexp.Regexp
		c  BookContainer
	}{
		{regexp.MustCompile(`(?i)\bepub\b`), ContainerEPUB},
		{regexp.MustCompile(`(?i)\bazw3?\b`), ContainerAZW3},
		{regexp.MustCompile(`(?i)\bmobi\b`), ContainerMOBI},
		{regexp.MustCompile(`(?i)\bpdf\b`), ContainerPDF},
		{regexp.MustCompile(`(?i)\b(m4b|m4a|aac)\b`), ContainerM4B},
		{regexp.MustCompile(`(?i)\bmp3\b`), ContainerMP3},
		{regexp.MustCompile(`(?i)\bflac\b`), ContainerFLAC},
	}
	audiobookRe  = regexp.MustCompile(`(?i)\b(audio ?books?|m4b|unabridged|abridged|narrated by|read by)\b`)
	ebookRe      = regexp.MustCompile(`(?i)\be-?books?\b`)
	retailRe     = regexp.MustCompile(`(?i)\bretail\b`)
	collectionRe = regexp.MustCompile(`(?i)\b(omnibus|box ?set|books? \d+ ?- ?\d+|complete (works|series|collection)|collection|anthology)\b`)
	isbnRe       = regexp.MustCompile(`(?i)\b(97[89][\d -]{10,14}\d|\d[\d -]{8,11}[\dx])\b`)
	bookYearRe   = regexp.MustCompile(`\b(1[5-9]\d\d|20[0-4]\d)\b`)
	bookTailRe   = regexp.MustCompile(`(?i)\s+(?:-\s+)?(?:narrated by|read by|isbn|unabridged|abridged|retail|audio ?books?|e-?books?)\b.*$`)
)

// ParseBook parses a book release title such as "Author - Title (2001)
// [EPUB]" or "Title by Author (Unabridged) [M4B]". It never fails: what it
// cannot read stays unknown. A title only says audiobook when it names an
// audiobook (a word or M4B); MP3 or FLAC alone stay unknown, as music does.
func ParseBook(title string) BookRelease {
	b := BookRelease{Retail: retailRe.MatchString(title), Collection: collectionRe.MatchString(title)}
	if s := isbnRe.FindString(title); s != "" {
		if isbn, ok := ValidISBN(s); ok {
			b.ISBN = known(isbn)
		}
		title = strings.Replace(title, s, " ", 1)
	}
	fillBookFormat(&b, title)
	if y := bookYearRe.FindString(title); y != "" {
		n, _ := strconv.Atoi(y)
		b.Year = known(n)
	}
	b.Author, b.Title, b.Group = bookNames(strings.TrimSpace(title))
	return b
}

func fillBookFormat(b *BookRelease, title string) {
	for _, r := range containerRules {
		if r.re.MatchString(title) {
			b.Container = known(r.c)
			break
		}
	}
	switch c := b.Container.Value; {
	case audiobookRe.MatchString(title):
		b.Family = known(BookAudiobook)
	case ebookRe.MatchString(title), c == ContainerEPUB, c == ContainerAZW3, c == ContainerMOBI, c == ContainerPDF:
		b.Family = known(BookEbook)
	}
	if r := firstRate(title); r > 0 {
		b.Bitrate = known(r)
	}
}

// bookNames splits author and title: "Author - Title", "Title by Author",
// or a dotted/underscored scene title with a trailing group.
func bookNames(title string) (author, work string, group Field[string]) {
	s := title
	if !strings.Contains(s, " ") {
		s = strings.NewReplacer("_", " ", ".", " ").Replace(s)
		if g := sceneRe.FindStringSubmatch(s); g != nil && strings.Count(s, "-") >= 2 {
			group = known(g[1])
			s = s[:len(s)-len(g[0])]
		}
		if !strings.Contains(s, " - ") {
			if a, rest, ok := strings.Cut(s, "-"); ok {
				s = a + " - " + strings.ReplaceAll(rest, "-", " ")
			}
		}
	}
	if a, b, ok := strings.Cut(s, " - "); ok {
		return clean(a), cleanBookTitle(b), group
	}
	if t, a, ok := strings.Cut(s, " by "); ok {
		return cleanBookTitle(a), cleanBookTitle(t), group
	}
	return "", cleanBookTitle(s), group
}

// cleanBookTitle drops bracketed tags and everything from the year, the
// format or a release tag on.
func cleanBookTitle(s string) string {
	s = cutAt(bookTailRe.ReplaceAllString(bracketRe.ReplaceAllString(s, ""), ""), bookYearRe)
	for _, r := range containerRules {
		s = cutAt(s, r.re)
	}
	return strings.Trim(clean(s), " -")
}

// ValidISBN normalises an ISBN-10 or ISBN-13 (hyphens and spaces dropped,
// x upper-cased) and verifies its checksum.
func ValidISBN(s string) (string, bool) {
	d := strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(s))
	switch {
	case len(d) == 13 && isbn13OK(d):
		return d, true
	case len(d) == 10 && isbn10OK(d):
		return d, true
	}
	return "", false
}

func isbn13OK(d string) bool {
	sum := 0
	for i, r := range d {
		if r < '0' || r > '9' {
			return false
		}
		sum += int(r-'0') * (1 + 2*(i%2))
	}
	return sum%10 == 0
}

func isbn10OK(d string) bool {
	sum := 0
	for i, r := range d {
		v := int(r - '0')
		switch {
		case r == 'X' && i == 9:
			v = 10
		case r < '0' || r > '9':
			return false
		}
		sum += v * (10 - i)
	}
	return sum%11 == 0
}

// ISBN13 is the ISBN-13 form of a valid ISBN-10 or ISBN-13; "" otherwise.
func ISBN13(s string) string {
	d, ok := ValidISBN(s)
	if !ok || len(d) == 13 {
		return d
	}
	body := "978" + d[:9]
	sum := 0
	for i, r := range body {
		sum += int(r-'0') * (1 + 2*(i%2))
	}
	return body + strconv.Itoa((10-sum%10)%10)
}
