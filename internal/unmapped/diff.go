// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package unmapped

import (
	"reflect"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

// TouchAfter is how old an unchanged entry's last-seen time gets before a
// scan writes it again; in between an unchanged folder costs no write.
const TouchAfter = 24 * time.Hour

// Seen is a media file one scan found: its path, size and modification time.
type Seen struct {
	Path       string
	Size       int64
	ModifiedAt time.Time
}

// Changes is what one root folder's scan does to its stored entries.
type Changes struct {
	Add       []Seen
	Update    []Update               // the file changed: new size, time and suggestions
	Touch     []domain.UnmappedEntry // unchanged, last seen long ago
	Unchanged []domain.UnmappedEntry // unchanged, nothing to write
	Remove    []domain.UnmappedEntry // the file went away
}

// Update pairs a stored entry with the file as the scan saw it.
type Update struct {
	Entry domain.UnmappedEntry
	Seen  Seen
}

// Diff compares a root folder's stored entries with what the scan saw. An
// unreachable root changes nothing: its entries stay until it is back.
func Diff(stored []domain.UnmappedEntry, seen []Seen, reachable bool, now time.Time) Changes {
	var c Changes
	if !reachable {
		return c
	}
	byPath := make(map[string]int, len(stored)) // index into stored
	for i, e := range stored {
		byPath[e.Path] = i
	}
	for _, s := range seen {
		i, ok := byPath[s.Path]
		delete(byPath, s.Path)
		var e domain.UnmappedEntry
		if ok {
			e = stored[i]
		}
		c.place(e, ok, s, now)
	}
	for _, e := range stored {
		if _, gone := byPath[e.Path]; gone {
			c.Remove = append(c.Remove, e)
		}
	}
	return c
}

// place files one seen file under what the scan does with it; stored tells
// whether e is its stored entry.
func (c *Changes) place(e domain.UnmappedEntry, stored bool, s Seen, now time.Time) {
	switch {
	case !stored:
		c.Add = append(c.Add, s)
	case e.Size != s.Size || !e.ModifiedAt.Equal(s.ModifiedAt):
		c.Update = append(c.Update, Update{Entry: e, Seen: s})
	case now.Sub(e.LastSeen) >= TouchAfter:
		c.Touch = append(c.Touch, e)
	default:
		c.Unchanged = append(c.Unchanged, e)
	}
}

// Refresh recomputes the suggestions of kept entries after the library
// changed and returns the ones whose suggestions differ, ready to write.
// Ignored entries keep theirs: no work is spent on them.
func Refresh(kept []domain.UnmappedEntry, suggest func(domain.UnmappedEntry) []domain.Suggestion) []domain.UnmappedEntry {
	var out []domain.UnmappedEntry
	for _, e := range kept {
		if e.Ignored {
			continue
		}
		next := suggest(e)
		if !sameSuggestions(e.Suggestions, next) {
			e.Suggestions = next
			out = append(out, e)
		}
	}
	return out
}

func sameSuggestions(a, b []domain.Suggestion) bool {
	if len(a) == 0 && len(b) == 0 {
		return true
	}
	return reflect.DeepEqual(a, b)
}
