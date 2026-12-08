// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package marks

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"
)

// meanings are the meanings every message relies on.
var meanings = []string{
	KindMovie, KindSeries, KindMusic, KindBook, KindOther,
	StatusDownloading, StatusSeeding, StatusStalled, StatusQueued, StatusPaused, StatusCompleted, StatusFailed,
	ProgressFull, ProgressPartial, ProgressEmpty,
	HealthFailing, HealthWarning, HealthFine,
	OutcomeDone, OutcomeRefused, OutcomeWaiting,
	ActionPriority, ActionDownload, ActionSearch, ActionRemove, ActionRefresh, ActionResume,
	FactRating, FactLibrary, NoteWarning, NoteInfo,
}

func TestTheEmbeddedVocabularyLoadsWithEveryMeaningInBothFamilies(t *testing.T) {
	v := All()
	if v.Version != 1 || len(v.Families) != 2 || v.Families[0].Key != Emoji || v.Families[1].Key != Text || v.Families[1].Name != "Character art" {
		t.Fatalf("%+v", v.Families)
	}
	byKey := map[string]Mark{}
	for _, m := range v.Marks {
		byKey[m.Key] = m
		if m.Description == "" || len(m.UsedIn) == 0 {
			t.Errorf("%s needs a description and where it is used", m.Key)
		}
	}
	for _, k := range meanings {
		m, ok := byKey[k]
		if !ok || m.Emoji == "" || m.Text == "" {
			t.Errorf("%s: %+v", k, m)
		}
	}
	for _, k := range Statuses {
		if byKey[k].Word == "" || byKey[k].Group != "status" {
			t.Errorf("status %s needs its legend word", k)
		}
	}
	for _, n := range v.Neutral {
		if n.Glyph == "" || n.Description == "" {
			t.Errorf("neutral %+v", n)
		}
	}
}

func TestEachMeaningHasOneMarkAndEachMarkOneMeaningPerFamily(t *testing.T) {
	for _, f := range []Family{Emoji, Text} {
		seen := map[string]string{}
		for glyph, key := range Glyphs(f) {
			if prev, ok := seen[glyph]; ok {
				t.Errorf("%s: %q used by %s and %s", f, glyph, prev, key)
			}
			seen[glyph] = key
			if !oneGrapheme(glyph) {
				t.Errorf("%s: %q of %s is not one symbol", f, glyph, key)
			}
		}
		for _, h := range []string{HealthFailing, HealthWarning, HealthFine} {
			for _, s := range Statuses {
				if Of(f, h) == Of(f, s) {
					t.Errorf("%s: health %s looks like status %s", f, h, s)
				}
			}
		}
	}
	if len(Glyphs(Emoji)) != len(Glyphs(Text)) || Glyphs(Text)["▼"] != StatusDownloading || Glyphs(Emoji)["🟢"] != StatusDownloading ||
		Glyphs(Emoji)["↓"] != SpeedDown || Glyphs(Text)["↓"] != SpeedDown {
		t.Fatalf("%v", Glyphs(Text))
	}
}

func oneGrapheme(g string) bool {
	n := utf8.RuneCountInString(g)
	return n == 1 || (n == 2 && strings.HasSuffix(g, "️"))
}

// edited is the embedded vocabulary with one change, as JSON.
func edited(t *testing.T, change func(*Vocabulary)) []byte {
	t.Helper()
	v := All()
	v.Marks = append([]Mark{}, v.Marks...)
	v.Neutral = append([]Neutral{}, v.Neutral...)
	change(&v)
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func markIndex(v *Vocabulary, key string) int {
	for i, m := range v.Marks {
		if m.Key == key {
			return i
		}
	}
	return -1
}

func TestABrokenVocabularyIsRefusedWithTheReason(t *testing.T) {
	for _, c := range []struct {
		name, want string
		change     func(*Vocabulary)
	}{
		{"a glyph shared", "status.stalled and status.downloading", func(v *Vocabulary) {
			v.Marks[markIndex(v, StatusStalled)].Emoji = Of(Emoji, StatusDownloading)
		}},
		{"a neutral glyph shared", "share", func(v *Vocabulary) { v.Marks[markIndex(v, StatusQueued)].Text = "↓" }},
		{"a key twice", "key status.queued twice", func(v *Vocabulary) { v.Marks = append(v.Marks, v.Marks[markIndex(v, StatusQueued)]) }},
		{"a neutral key twice", "key speed.down twice", func(v *Vocabulary) { v.Neutral = append(v.Neutral, v.Neutral[0]) }},
		{"one family missing", "status.queued has no text mark", func(v *Vocabulary) { v.Marks[markIndex(v, StatusQueued)].Text = "" }},
		{"no emoji", "status.queued has no emoji mark", func(v *Vocabulary) { v.Marks[markIndex(v, StatusQueued)].Emoji = "" }},
		{"two symbols", "not one symbol", func(v *Vocabulary) { v.Marks[markIndex(v, StatusQueued)].Text = "ab" }},
		{"an empty neutral glyph", "speed.down has no glyph", func(v *Vocabulary) { v.Neutral[0].Glyph = "" }},
		{"a status without its word", "status.queued has no word", func(v *Vocabulary) { v.Marks[markIndex(v, StatusQueued)].Word = "" }},
		{"a required meaning missing", "missing note.info", func(v *Vocabulary) {
			v.Marks = append(v.Marks[:markIndex(v, NoteInfo)], v.Marks[markIndex(v, NoteInfo)+1:]...)
		}},
		{"a neutral glyph missing", "missing cut", func(v *Vocabulary) { v.Neutral = v.Neutral[:len(v.Neutral)-1] }},
		{"an unknown message type", "unknown message type", func(v *Vocabulary) { v.Marks[0].UsedIn = []string{"nowhere"} }},
		{"an unknown neutral message type", "unknown message type", func(v *Vocabulary) { v.Neutral[0].UsedIn = []string{"nowhere"} }},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := Parse(edited(t, c.change))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("%v", err)
			}
		})
	}
	if _, err := Parse([]byte("{")); err == nil {
		t.Fatal("unreadable JSON is refused")
	}
	if _, err := Parse(edited(t, func(*Vocabulary) {})); err != nil {
		t.Fatal(err)
	}
}

func TestTheFamilyComesFromTheSetting(t *testing.T) {
	for in, want := range map[string]Family{"": Emoji, "bogus": Emoji, "emoji": Emoji, "text": Text} {
		if got := FamilyOf(in); got != want {
			t.Errorf("%q → %s", in, got)
		}
	}
}

func TestOfGivesTheMarkOfEachFamily(t *testing.T) {
	for _, m := range All().Marks {
		if Of(Emoji, m.Key) != m.Emoji || Of(Text, m.Key) != m.Text {
			t.Errorf("%s", m.Key)
		}
	}
	for _, n := range All().Neutral {
		if Of(Emoji, n.Key) != n.Glyph || Of(Text, n.Key) != n.Glyph {
			t.Errorf("%s", n.Key)
		}
	}
	if Of(Emoji, StatusDownloading) != "🟢" || Of(Text, KindSeries) != "▤" || Of(Emoji, Separator) != "·" {
		t.Fatal("the agreed marks")
	}
	if Word(StatusStalled) != "stalled" || Word(KindMovie) != "" {
		t.Fatal(Word(StatusStalled))
	}
	defer func() {
		if recover() == nil {
			t.Fatal("an unknown key is a programming error")
		}
	}()
	Of(Emoji, "no.such")
}

func TestTheBarNeverShowsFullBeforeTheEndNorEmptyOnceAnythingArrived(t *testing.T) {
	for _, c := range []struct {
		p           float64
		emoji, text string
	}{
		{-0.1, "⬜⬜⬜⬜⬜", "□□□□□"},
		{0, "⬜⬜⬜⬜⬜", "□□□□□"},
		{0.001, "🟨⬜⬜⬜⬜", "◧□□□□"},
		{0.04, "🟨⬜⬜⬜⬜", "◧□□□□"},
		{0.19, "🟨⬜⬜⬜⬜", "◧□□□□"},
		{0.2, "🟩⬜⬜⬜⬜", "■□□□□"},
		{0.21, "🟩🟨⬜⬜⬜", "■◧□□□"},
		{0.5, "🟩🟩🟨⬜⬜", "■■◧□□"},
		{0.8, "🟩🟩🟩🟩⬜", "■■■■□"},
		{0.99, "🟩🟩🟩🟩🟨", "■■■■◧"},
		{0.9999, "🟩🟩🟩🟩🟨", "■■■■◧"},
		{1, "🟩🟩🟩🟩🟩", "■■■■■"},
		{1.2, "🟩🟩🟩🟩🟩", "■■■■■"},
	} {
		if got := Bar(c.p, Emoji); got != c.emoji {
			t.Errorf("%v emoji: %s", c.p, got)
		}
		if got := Bar(c.p, Text); got != c.text {
			t.Errorf("%v text: %s", c.p, got)
		}
	}
}
