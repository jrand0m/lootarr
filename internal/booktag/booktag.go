// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package booktag reads what a book file says about itself: the EPUB
// package document, the MOBI/AZW3 EXTH header, or the tags of an audio
// file. A file it cannot read gives no evidence and never an error that
// blocks an import; the file names then decide.
package booktag

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jrand0m/lootarr/internal/audiotag"
	"github.com/jrand0m/lootarr/internal/parse"
)

// Source names where evidence came from.
type Source string

// Evidence sources.
const (
	SourceEPUB  Source = "epub"
	SourceMOBI  Source = "mobi"
	SourceAudio Source = "audio"
)

// Evidence is what one file says about the book it holds.
type Evidence struct {
	Source Source   `json:"source,omitempty"`
	ISBNs  []string `json:"isbns,omitempty"` // valid ISBN-13s
	ASIN   string   `json:"asin,omitempty"`
	Title  string   `json:"title,omitempty"`
	Author string   `json:"author,omitempty"`
	Album  string   `json:"album,omitempty"`
	Track  int      `json:"track,omitempty"`
	Disc   int      `json:"disc,omitempty"`
}

// readers by lower-case extension.
var readers = map[string]func(f *os.File, size int64) Evidence{
	".epub": readEPUB, ".mobi": readMOBI, ".azw3": readMOBI, ".azw": readMOBI,
	".mp3": readAudio, ".m4b": readAudio, ".m4a": readAudio, ".flac": readAudio, ".ogg": readAudio, ".aac": readAudio,
}

// Read reads the evidence of one file; only a file that cannot be opened is
// an error.
func Read(path string) (Evidence, error) {
	f, err := os.Open(path)
	if err != nil {
		return Evidence{}, err
	}
	defer f.Close()
	read := readers[strings.ToLower(filepath.Ext(path))]
	st, err := f.Stat()
	if read == nil || err != nil {
		return Evidence{}, err
	}
	return read(f, st.Size()), nil
}

func readAudio(f *os.File, size int64) Evidence {
	tags, err := audiotag.ReadFrom(f, size)
	if err != nil {
		return Evidence{}
	}
	author := tags.Artist
	if author == "" {
		author = tags.AlbumArtist
	}
	return Evidence{Source: SourceAudio, Title: tags.Title, Author: author, Album: tags.Album, Track: tags.Track, Disc: tags.Disc}
}

// isbns keeps the valid ISBNs among identifier values, as ISBN-13s; an
// identifier may carry a urn:isbn: or "isbn" prefix. Each ISBN is kept once.
func isbns(values ...string) []string {
	var out []string
	for _, v := range values {
		v = strings.TrimSpace(strings.ToLower(v))
		v = strings.TrimPrefix(strings.TrimPrefix(v, "urn:isbn:"), "isbn")
		if d := parse.ISBN13(strings.TrimLeft(v, ": ")); d != "" && !slices.Contains(out, d) {
			out = append(out, d)
		}
	}
	return out
}
