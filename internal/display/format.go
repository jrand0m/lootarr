// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package display

import (
	"fmt"
	"strings"
)

// MaxName is the longest name shown, in characters.
const MaxName = 60

// String is the display name, cut to MaxName characters.
func (d Display) String() string { return cut(d.name()) }

func (d Display) name() string {
	switch {
	case d.Artist != "":
		return d.music()
	case d.Title == "":
		return d.Cleaned
	case d.AirDate != "":
		return d.Title + " " + d.AirDate
	case len(d.Seasons) > 0:
		return d.Title + " " + d.numbers()
	case d.Year > 0:
		return fmt.Sprintf("%s (%d)", d.Title, d.Year)
	}
	return d.Title
}

func (d Display) music() string {
	switch {
	case d.Discography:
		return d.Artist + " · discography"
	case d.Albums > 1:
		return fmt.Sprintf("%s · %d albums", d.Artist, d.Albums)
	case d.Album != "":
		return d.Artist + " – " + d.Album
	}
	return d.Artist
}

// numbers are S18E02, S18E01–E03, S16 or S01–S03.
func (d Display) numbers() string {
	s := fmt.Sprintf("S%02d", d.Seasons[0])
	if n := len(d.Episodes); n > 0 {
		s += fmt.Sprintf("E%02d", d.Episodes[0])
		if n > 1 {
			s += fmt.Sprintf("–E%02d", d.Episodes[n-1])
		}
		return s
	}
	if n := len(d.Seasons); n > 1 {
		s += fmt.Sprintf("–S%02d", d.Seasons[n-1])
	}
	return s
}

// cut keeps at most MaxName characters, the last one an ellipsis when cut.
func cut(s string) string {
	r := []rune(s)
	if len(r) <= MaxName {
		return s
	}
	return strings.TrimSpace(string(r[:MaxName-1])) + "…"
}
