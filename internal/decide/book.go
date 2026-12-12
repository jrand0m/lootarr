// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package decide

import (
	"slices"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/parse"
)

// Family is a quality ladder. A profile allows qualities of one family only,
// and each kind uses its own families: video for TV and movies, audio for
// music, ebook or audiobook for books.
type Family string

const (
	FamilyVideo     Family = "video"
	FamilyAudio     Family = "audio"
	FamilyEbook     Family = "ebook"
	FamilyAudiobook Family = "audiobook"
)

var kindFamilies = map[domain.MediaKind][]Family{
	domain.KindTV: {FamilyVideo}, domain.KindMovie: {FamilyVideo}, domain.KindMusic: {FamilyAudio},
	domain.KindBook: {FamilyEbook, FamilyAudiobook},
}

// FamilyOf is the ladder a quality is on.
func FamilyOf(id QualityID) Family {
	_, audio := audioTiers[id]
	switch f, book := bookFamilies[id]; {
	case book:
		return f
	case audio:
		return FamilyAudio
	default:
		return FamilyVideo
	}
}

// ladderProblem says why a quality cannot join a profile of kind whose
// qualities so far are on family *fam ("" = none yet); it records the family.
func ladderProblem(kind domain.MediaKind, id QualityID, fam *Family) string {
	f := FamilyOf(id)
	switch {
	case !slices.Contains(kindFamilies[kind], f):
		return "is not on this kind's ladder"
	case *fam != "" && *fam != f:
		return "is on another ladder than the profile's other qualities"
	}
	*fam = f
	return ""
}

var (
	bookFamilies = map[QualityID]Family{}
	bookDefs     = map[QualityID]QualityDefinition{}
	bookLadders  = map[parse.BookFamily][]Quality{}
)

// The book ladders, worst first, with their size bounds in MB per minute
// (an ebook counts the default runtime of the kind).
func init() {
	rows := []struct {
		fam                 parse.BookFamily
		id, name            string
		min, preferred, max float64
	}{
		{parse.BookEbook, "ebook-unknown", "Unknown ebook", 0, 0.05, 1},
		{parse.BookEbook, "ebook-pdf", "PDF", 0, 0.05, 1},
		{parse.BookEbook, "ebook-mobi", "MOBI", 0, 0.05, 1},
		{parse.BookEbook, "ebook-azw3", "AZW3", 0, 0.05, 1},
		{parse.BookEbook, "ebook-epub", "EPUB", 0, 0.05, 1},
		{parse.BookAudiobook, "audiobook-unknown", "Unknown audiobook", 0, 0.5, 12},
		{parse.BookAudiobook, "audiobook-mp3-low", "Audiobook MP3-low", 0, 0.25, 1},
		{parse.BookAudiobook, "audiobook-mp3", "Audiobook MP3", 0.2, 0.5, 2},
		{parse.BookAudiobook, "audiobook-m4b", "Audiobook M4B", 0.2, 0.5, 2},
		{parse.BookAudiobook, "audiobook-flac", "Audiobook FLAC", 1, 5, 12},
	}
	for _, r := range rows {
		id := QualityID(r.id)
		q := Quality{ID: id, Name: r.name, Rank: len(bookLadders[r.fam])}
		bookLadders[r.fam] = append(bookLadders[r.fam], q)
		bookFamilies[id] = Family(r.fam)
		bookDefs[id] = QualityDefinition{min: r.min, preferred: r.preferred, max: r.max}
		byID[id], byName[r.name] = q, id
	}
}

// BookLadder returns the ladder of one book family, worst first.
func BookLadder(f parse.BookFamily) []Quality { return slices.Clone(bookLadders[f]) }

const (
	ebookUnknown     QualityID = "ebook-unknown"
	audiobookUnknown QualityID = "audiobook-unknown"
	audiobookCat               = 3030
	ebookCat                   = 7020
)

var (
	ebookIDs = map[parse.BookContainer]QualityID{parse.ContainerPDF: "ebook-pdf", parse.ContainerMOBI: "ebook-mobi",
		parse.ContainerAZW3: "ebook-azw3", parse.ContainerEPUB: "ebook-epub"}
	audiobookIDs = map[parse.BookContainer]QualityID{parse.ContainerM4B: "audiobook-m4b", parse.ContainerFLAC: "audiobook-flac"}
)

// BookQualityOf maps what a book title (and its indexer categories) states
// to a rung of the book ladders. A title that names no family takes it from
// the categories, else from fallback (the wanted format), else ebook; a
// rung read without its format reports confident=false.
func BookQualityOf(b parse.BookRelease, categories []int, fallback parse.BookFamily) (Quality, bool) {
	id, confident := bookID(b, bookFamily(b, categories, fallback))
	return byID[id], confident
}

func bookFamily(b parse.BookRelease, categories []int, fallback parse.BookFamily) parse.BookFamily {
	switch {
	case b.Family.Known:
		return b.Family.Value
	case slices.Contains(categories, audiobookCat):
		return parse.BookAudiobook
	case slices.Contains(categories, ebookCat), fallback == "":
		return parse.BookEbook
	}
	return fallback
}

func bookID(b parse.BookRelease, fam parse.BookFamily) (QualityID, bool) {
	c := b.Container.Value
	if fam == parse.BookEbook {
		id, ok := ebookIDs[c]
		return orDefault(id, ok, ebookUnknown)
	}
	if c == parse.ContainerMP3 {
		return mp3BookID(b)
	}
	id, ok := audiobookIDs[c]
	return orDefault(id, ok, audiobookUnknown)
}

func orDefault(id QualityID, ok bool, def QualityID) (QualityID, bool) {
	if !ok {
		return def, false
	}
	return id, true
}

// lowBitrate is the bitrate under which an MP3 audiobook is "low".
const lowBitrate = 64

func mp3BookID(b parse.BookRelease) (QualityID, bool) {
	switch {
	case !b.Bitrate.Known:
		return "audiobook-mp3", false
	case b.Bitrate.Value < lowBitrate:
		return "audiobook-mp3-low", true
	}
	return "audiobook-mp3", true
}

func bookSpecs() []ProfileSpec {
	return []ProfileSpec{
		{Name: "Ebook", Kind: domain.KindBook, Groups: single("ebook-pdf", "ebook-mobi", "ebook-azw3", "ebook-epub"),
			Cutoff: "ebook-epub", Upgrades: true},
		{Name: "Audiobook", Kind: domain.KindBook, Groups: single("audiobook-mp3", "audiobook-m4b", "audiobook-flac"),
			Cutoff: "audiobook-m4b", Upgrades: true},
	}
}
