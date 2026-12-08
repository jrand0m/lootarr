// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package display

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/parse"
)

// FromRelease reads a release name: music by artist and album (for a music
// download, or a name with an audio format), anything else by title with
// its episode, season, air date or year. A name read without any of those
// is shown cleaned up.
func FromRelease(name string, kind domain.MediaKind) Display {
	if m := parse.ParseMusic(name); isMusic(m, kind) {
		return music(m)
	}
	return video(name)
}

// isMusic reports whether a release reads as music: an artist, and a music
// download or, of no known kind, an audio format or a discography.
func isMusic(m parse.MusicRelease, kind domain.MediaKind) bool {
	if m.Artist == "" {
		return false
	}
	return kind == domain.KindMusic || kind == "" && (m.Format.Known || m.Discography)
}

// video reads a title with its numbers, else cleans the name up.
func video(name string) Display {
	p := parse.ParseRelease(name)
	d := Display{Seasons: p.Episode.Seasons, Episodes: p.Episode.Episodes, AirDate: p.Episode.AirDate}
	if p.Year.Known {
		d.Year = p.Year.Value
	}
	if p.Year.Known || len(d.Seasons) > 0 || d.AirDate != "" {
		d.Title = p.Title
	}
	if d.Title == "" {
		d = Display{Cleaned: cut(cleaned(name))}
	}
	return d
}

func music(m parse.MusicRelease) Display {
	d := Display{Artist: m.Artist, Discography: m.Discography}
	if !m.Discography {
		d.Album = m.Album
	}
	return d
}

var (
	tagRe    = regexp.MustCompile(`\[[^\]]*\]|\{[^}]*\}`)
	groupRe  = regexp.MustCompile(`-[A-Za-z0-9]+$`)
	extRe    = regexp.MustCompile(`(?i)\.(iso|img|zip|rar|7z|tar|gz|mkv|mp4|avi|mp3|flac|epub|pdf|exe|dmg|deb)$`)
	spacesRe = regexp.MustCompile(`\s+`)
)

// cleaned is a release name without bracketed tags, dots and underscores
// read as spaces (a dot between digits stays), and without its group; a
// file name loses its extension and keeps the rest.
func cleaned(name string) string {
	s := strings.TrimSpace(tagRe.ReplaceAllString(name, " "))
	if file := extRe.ReplaceAllString(s, ""); file != s {
		s = file
	} else {
		s = groupRe.ReplaceAllString(s, "")
	}
	return strings.TrimSpace(spacesRe.ReplaceAllString(spaced(s), " "))
}

// spaced reads underscores, and dots not between two digits, as spaces.
func spaced(s string) string {
	r := []rune(s)
	for i, c := range r {
		if c == '_' || c == '.' && !between(r, i, unicode.IsDigit) {
			r[i] = ' '
		}
	}
	return string(r)
}

// between reports whether the runes on both sides of i pass is.
func between(r []rune, i int, is func(rune) bool) bool {
	return i > 0 && i < len(r)-1 && is(r[i-1]) && is(r[i+1])
}
