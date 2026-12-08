// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package display names a download the way a person does: "Family Guy
// S18E02", "Predestination (2014)", "Joe Satriani – Black Swans and Wormhole
// Wizards", taken from what lootarr knows of the item, else read from the
// release name (pure).
package display

// Display is what a download is, in the parts a name is made of.
type Display struct {
	Title       string `json:"title,omitempty"`    // "" when nothing could be read
	Year        int    `json:"year,omitempty"`     // a movie's
	Seasons     []int  `json:"seasons,omitempty"`  // one or more; a pack when Episodes is empty
	Episodes    []int  `json:"episodes,omitempty"` // within Seasons[0]
	AirDate     string `json:"airDate,omitempty"`  // daily shows, YYYY-MM-DD
	Artist      string `json:"artist,omitempty"`
	Album       string `json:"album,omitempty"`  // one album
	Albums      int    `json:"albums,omitempty"` // several albums (0 = one or unknown)
	Discography bool   `json:"discography,omitempty"`
	Cleaned     string `json:"cleaned,omitempty"` // the release name tidied, when no title was read
}

// Labels are lootarr's own names for a download's items: the library's
// title and year, the linked episodes or seasons, the album and artist.
type Labels struct {
	Title    string
	Year     int
	Artist   string
	Album    string
	Seasons  []int
	Episodes []int
	Albums   int
}

// Merge names a download from the library's labels, keeping the release's
// numbering when the release states one (a season pack stays a pack).
func Merge(r Display, l Labels) Display {
	d := r
	d.Title = or(l.Title, r.Title)
	d.Year = or(l.Year, r.Year)
	d.Artist = or(l.Artist, r.Artist)
	d.Album = or(l.Album, r.Album)
	d.Albums = or(l.Albums, r.Albums)
	if len(r.Seasons) == 0 && r.AirDate == "" {
		d.Seasons, d.Episodes = l.Seasons, l.Episodes
	}
	return d
}

// or is a if set, else b.
func or[T comparable](a, b T) T {
	var zero T
	if a != zero {
		return a
	}
	return b
}
