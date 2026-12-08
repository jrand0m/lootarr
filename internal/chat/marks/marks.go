// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package marks is the one vocabulary of the symbols the chat bot's
// messages use: each meaning has one mark in the emoji family and one in
// the character-art family (plain symbols every font shows), and a few
// neutral glyphs read the same in both. The bot and the message previews
// read the same file.
package marks

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// Family is a set of marks; a message uses one family only.
type Family string

// The families.
const (
	Emoji Family = "emoji"
	Text  Family = "text"
)

// FamilyInfo names a family.
type FamilyInfo struct {
	Key  Family `json:"key"`
	Name string `json:"name"`
}

// Mark is one meaning with its mark in each family.
type Mark struct {
	Key         string   `json:"key"`
	Group       string   `json:"group"`
	Word        string   `json:"word,omitempty"`
	Emoji       string   `json:"emoji"`
	Text        string   `json:"text"`
	Description string   `json:"description"`
	UsedIn      []string `json:"usedIn"`
}

// Neutral is one glyph shared by both families.
type Neutral struct {
	Key         string   `json:"key"`
	Glyph       string   `json:"glyph"`
	Description string   `json:"description"`
	UsedIn      []string `json:"usedIn"`
}

// Vocabulary is the whole file.
type Vocabulary struct {
	Version  int          `json:"version"`
	Families []FamilyInfo `json:"families"`
	Marks    []Mark       `json:"marks"`
	Neutral  []Neutral    `json:"neutral"`
}

//go:embed marks.json
var data []byte

var vocab = mustParse(data)

func mustParse(b []byte) Vocabulary {
	v, err := Parse(b)
	if err != nil {
		panic(err)
	}
	return v
}

// Parse reads a vocabulary and checks it.
func Parse(b []byte) (Vocabulary, error) {
	var v Vocabulary
	if err := json.Unmarshal(b, &v); err != nil {
		return Vocabulary{}, fmt.Errorf("marks: %w", err)
	}
	return v, v.check()
}

// glyph is one symbol of a family with the key that owns it.
type glyph struct{ key, glyph, family string }

// glyphs are every symbol of the vocabulary, family by family.
func (v Vocabulary) glyphs() []glyph {
	var out []glyph
	for _, m := range v.Marks {
		out = append(out, glyph{m.Key, m.Emoji, string(Emoji)}, glyph{m.Key, m.Text, string(Text)})
	}
	for _, n := range v.Neutral {
		out = append(out, glyph{n.Key, n.Glyph, string(Emoji)}, glyph{n.Key, n.Glyph, string(Text)})
	}
	return out
}

// check enforces one mark per meaning and family, one meaning per mark,
// one symbol per mark, legend words on statuses and every needed meaning.
func (v Vocabulary) check() error {
	keys := map[string]bool{}
	var errs []string
	for _, k := range v.keys() {
		if keys[k] {
			errs = append(errs, "key "+k+" twice")
		}
		keys[k] = true
	}
	errs = append(errs, v.checkMarks()...)
	errs = append(errs, checkGlyphs(v.glyphs())...)
	for _, k := range required {
		if !keys[k] {
			errs = append(errs, "missing "+k)
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("marks: %s", strings.Join(errs, "; "))
	}
	return nil
}

func (v Vocabulary) keys() []string {
	var out []string
	for _, m := range v.Marks {
		out = append(out, m.Key)
	}
	for _, n := range v.Neutral {
		out = append(out, n.Key)
	}
	return out
}

func (v Vocabulary) checkMarks() []string {
	var errs []string
	for _, m := range v.Marks {
		for f, g := range map[Family]string{Emoji: m.Emoji, Text: m.Text} {
			if g == "" {
				errs = append(errs, fmt.Sprintf("%s has no %s mark", m.Key, f))
			}
		}
		if m.Group == "status" && m.Word == "" {
			errs = append(errs, m.Key+" has no word")
		}
		errs = append(errs, checkUsedIn(m.Key, m.UsedIn)...)
	}
	for _, n := range v.Neutral {
		if n.Glyph == "" {
			errs = append(errs, n.Key+" has no glyph")
		}
		errs = append(errs, checkUsedIn(n.Key, n.UsedIn)...)
	}
	return errs
}

func checkUsedIn(key string, used []string) []string {
	var errs []string
	for _, u := range used {
		if !slices.Contains(MessageTypes, u) {
			errs = append(errs, fmt.Sprintf("%s: unknown message type %q", key, u))
		}
	}
	return errs
}

func checkGlyphs(gs []glyph) []string {
	var errs []string
	owner := map[string]string{}
	for _, g := range gs {
		if g.glyph == "" {
			continue // reported as a missing mark
		}
		if !oneSymbol(g.glyph) {
			errs = append(errs, fmt.Sprintf("%s: %q is not one symbol", g.key, g.glyph))
		}
		at := g.family + " " + g.glyph
		if prev, ok := owner[at]; ok && prev != g.key {
			errs = append(errs, fmt.Sprintf("%s and %s share %q", g.key, prev, g.glyph))
		}
		owner[at] = g.key
	}
	return errs
}

// oneSymbol is one character, optionally asked to show as emoji (U+FE0F).
func oneSymbol(g string) bool {
	n := utf8.RuneCountInString(g)
	return n == 1 || (n == 2 && strings.HasSuffix(g, "️"))
}

// All is the vocabulary.
func All() Vocabulary { return vocab }

// FamilyOf reads the bot's setting: the character-art family when asked
// for, else emoji.
func FamilyOf(setting string) Family {
	if Family(setting) == Text {
		return Text
	}
	return Emoji
}

var byKey = index(vocab)

func index(v Vocabulary) map[string]Mark {
	out := map[string]Mark{}
	for _, m := range v.Marks {
		out[m.Key] = m
	}
	for _, n := range v.Neutral {
		out[n.Key] = Mark{Key: n.Key, Emoji: n.Glyph, Text: n.Glyph}
	}
	return out
}

// Of is the mark of a meaning in a family. Keys are the constants of this
// package; an unknown one is a programming error.
func Of(f Family, key string) string {
	m, ok := byKey[key]
	if !ok {
		panic("marks: unknown key " + key)
	}
	if f == Text {
		return m.Text
	}
	return m.Emoji
}

// Word is a status's legend word ("" for other meanings).
func Word(key string) string { return byKey[key].Word }

// Glyphs maps every symbol of a family, neutral ones included, onto its key.
func Glyphs(f Family) map[string]string {
	out := map[string]string{}
	for _, g := range vocab.glyphs() {
		if g.family == string(f) {
			out[g.glyph] = g.key
		}
	}
	return out
}

// Steps is how many steps a progress bar has.
const Steps = 5

// Bar is a progress fraction as five steps: full steps, at most one
// partial step and empty steps. It shows empty only at 0 and full only at 1.
func Bar(p float64, f Family) string {
	full, partial := 0, 0
	switch {
	case p >= 1:
		full = Steps
	case p > 0:
		full = int(p * Steps)
		if p*Steps > float64(full) {
			partial = 1
		}
	}
	return strings.Repeat(Of(f, ProgressFull), full) + strings.Repeat(Of(f, ProgressPartial), partial) +
		strings.Repeat(Of(f, ProgressEmpty), Steps-full-partial)
}
