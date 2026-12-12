// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/jrand0m/lootarr/internal/chat/marks"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// TestFixtureMarks checks every rendered message: each symbol is a mark of
// the message's family or a neutral glyph, none belongs to the other
// family only, and every message not built to break a limit fits the
// platform's limits.
func TestFixtureMarks(t *testing.T) {
	for _, fx := range readFixtures(t) {
		name := fx.Type + "--" + fx.Sample + "--" + string(fx.Family)
		for _, p := range markProblems(fx.Message, fx.Family) {
			t.Errorf("%s: %s", name, p)
		}
		if over := limitBreaches(fx.Message, fx.Limits); len(over) > 0 != fx.Breach {
			t.Errorf("%s: breach=%v but %v", name, fx.Breach, over)
		}
	}
}

// TestFixtureMarksStatusFirst checks that every download row of every
// message opens with its status mark, so the marks of a list stand in one
// column under the summary's.
func TestFixtureMarksStatusFirst(t *testing.T) {
	rows := 0
	for _, fx := range readFixtures(t) {
		for _, l := range fx.Message.Lines {
			if !isDownloadRow(l, fx.Family) {
				continue
			}
			rows++
			if first := strings.Fields(l[0].Text); len(first) == 0 || !isStatusMark(first[0], fx.Family) {
				t.Errorf("%s--%s--%s: row does not open with a status mark: %q", fx.Type, fx.Sample, fx.Family, spansText(l))
			}
		}
	}
	if rows == 0 {
		t.Fatal("no download rows in the fixtures")
	}
}

// isDownloadRow reports a line built as a download row: a progress bar in
// its first span, then its handle (or the placeholder of one) in code.
func isDownloadRow(l []abi.ChatSpan, f marks.Family) bool {
	if len(l) < 2 || l[1].Style != abi.StyleCode {
		return false
	}
	return slices.ContainsFunc([]string{marks.ProgressFull, marks.ProgressPartial, marks.ProgressEmpty}, func(key string) bool {
		return strings.Contains(l[0].Text, marks.Of(f, key))
	})
}

func isStatusMark(s string, f marks.Family) bool {
	return slices.ContainsFunc(marks.Statuses, func(key string) bool { return marks.Of(f, key) == s })
}

// TestEveryMessageTypeHasFixturesInBothFamilies checks that each message
// type of the vocabulary has at least one rendered sample per family.
func TestEveryMessageTypeHasFixturesInBothFamilies(t *testing.T) {
	have := map[string]bool{}
	for _, fx := range readFixtures(t) {
		have[fx.Type+"/"+string(fx.Family)] = true
	}
	for _, typ := range marks.MessageTypes {
		for _, f := range families {
			if !have[typ+"/"+string(f)] {
				t.Errorf("no %s fixture of %s", f, typ)
			}
		}
	}
}

// TestFixturesUseMarksWhereTheVocabularySays checks that every mark in a
// message is one the vocabulary lists for the message's type, so the
// vocabulary pages say where each mark appears.
func TestFixturesUseMarksWhereTheVocabularySays(t *testing.T) {
	for _, fx := range readFixtures(t) {
		for _, p := range misplacedMarks(fx.Message, fx.Family, fx.Type) {
			t.Errorf("%s--%s--%s: %s", fx.Type, fx.Sample, fx.Family, p)
		}
	}
}

// misplacedMarks lists the marks of a message whose vocabulary entry does
// not name typ.
func misplacedMarks(m abi.ChatMessage, f marks.Family, typ string) []string {
	used := usedIn()
	keys := marks.Glyphs(f)
	var out []string
	for _, text := range messageTexts(m) {
		for _, g := range symbols(text) {
			if key, ok := keys[g]; ok && !slices.Contains(used[key], typ) {
				out = append(out, fmt.Sprintf("%s (%q) is not listed for %s, in %q", key, g, typ, text))
			}
		}
	}
	return out
}

// usedIn maps every key of the vocabulary onto the types it is listed for.
func usedIn() map[string][]string {
	v := marks.All()
	out := map[string][]string{}
	for _, m := range v.Marks {
		out[m.Key] = m.UsedIn
	}
	for _, n := range v.Neutral {
		out[n.Key] = n.UsedIn
	}
	return out
}

// TestHandlesAreOnlyCode checks that a download's handle, and the
// placeholder of one without, appear only as code spans.
func TestHandlesAreOnlyCode(t *testing.T) {
	all := readFixtures(t)
	handles := map[string]bool{noHandle: true}
	for _, fx := range all {
		for _, l := range fx.Message.Lines {
			for _, s := range l {
				if s.Style == abi.StyleCode && !strings.HasPrefix(s.Text, "/") { // commands are code too
					handles[s.Text] = true
				}
			}
		}
	}
	for _, fx := range all {
		for _, p := range looseHandles(fx.Message, handles) {
			t.Errorf("%s--%s--%s: %s", fx.Type, fx.Sample, fx.Family, p)
		}
	}
}

// looseHandles lists the spans that hold a handle as a word without being
// code.
func looseHandles(m abi.ChatMessage, handles map[string]bool) []string {
	var out []string
	for _, l := range m.Lines {
		for _, s := range l {
			if s.Style == abi.StyleCode {
				continue
			}
			for _, w := range strings.Fields(s.Text) {
				if handles[strings.Trim(w, ".,:;()")] {
					out = append(out, fmt.Sprintf("handle %q outside code in %q", w, s.Text))
				}
			}
		}
	}
	return out
}

// texts of a message: its spans and its button labels.
func messageTexts(m abi.ChatMessage) []string {
	var out []string
	for _, l := range m.Lines {
		for _, s := range l {
			out = append(out, s.Text)
		}
	}
	for _, row := range m.Buttons {
		for _, b := range row {
			out = append(out, b.Label)
		}
	}
	return out
}

// symbols are the non-ASCII symbols of a text, each with its emoji
// presentation selector when it has one.
func symbols(s string) []string {
	var out []string
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		if r < 0x80 || r == '️' || unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsSpace(r) || unicode.IsMark(r) {
			continue
		}
		g := string(r)
		if i+1 < len(rs) && rs[i+1] == '️' {
			g += "️"
		}
		out = append(out, g)
	}
	return out
}

// markProblems lists symbols of a message that are not marks of family:
// another family's marks, and symbols outside the vocabulary (plain
// punctuation such as dashes and quotes is allowed).
func markProblems(m abi.ChatMessage, f marks.Family) []string {
	own, other := marks.Glyphs(f), marks.Glyphs(marks.Emoji)
	if f == marks.Emoji {
		other = marks.Glyphs(marks.Text)
	}
	var out []string
	for _, text := range messageTexts(m) {
		for _, g := range symbols(text) {
			_, mine := own[g]
			key, theirs := other[g]
			r := []rune(g)[0]
			switch {
			case mine:
			case theirs:
				out = append(out, fmt.Sprintf("%q is the other family's %s, in %q", g, key, text))
			case !unicode.IsPunct(r):
				out = append(out, fmt.Sprintf("%q is not in the vocabulary, in %q", g, text))
			}
		}
	}
	return out
}

// limitBreaches lists the platform limits a message goes over.
func limitBreaches(m abi.ChatMessage, l limits) []string {
	var out []string
	text := l.Text
	if m.Photo != nil {
		text = l.Caption
	}
	if n := linesLen(m.Lines); n > text {
		out = append(out, fmt.Sprintf("%d characters of %d", n, text))
	}
	count := 0
	for _, row := range m.Buttons {
		count += len(row)
		if len(row) > l.RowButtons {
			out = append(out, fmt.Sprintf("%d buttons in a row", len(row)))
		}
		for _, b := range row {
			if len(b.Data) > l.DataBytes {
				out = append(out, fmt.Sprintf("%d bytes of data on %q", len(b.Data), b.Label))
			}
		}
	}
	if count > l.Buttons {
		out = append(out, fmt.Sprintf("%d buttons", count))
	}
	return out
}

func TestTheMarkCheckCatchesMixedAndUnknownSymbols(t *testing.T) {
	mixed := message(line(plain("🟢 Dune · ◧□□□□ – “ok” 📅")))
	mixed.Buttons = [][]abi.ChatButton{{{Label: "‖ Pause"}}}
	got := strings.Join(markProblems(mixed, marks.Emoji), "\n")
	for _, want := range []string{`"◧" is the other family's progress.partial`, `"□"`, `"📅" is not in the vocabulary`, `"‖" is the other family's status.paused`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in\n%s", want, got)
		}
	}
	for _, ok := range []string{"–", "“", "”", "🟢", "·"} {
		if strings.Contains(got, `"`+ok+`" is`) {
			t.Errorf("own marks, neutral glyphs and punctuation pass:\n%s", got)
		}
	}
	if p := markProblems(message(line(plain("⏸️ paused, ⏸ bare"))), marks.Emoji); len(p) != 1 || !strings.Contains(p[0], `"⏸"`) {
		t.Errorf("an emoji is checked with its selector: %v", p)
	}
	if p := markProblems(message(line(plain("▼ ◧ ‖ ⓘ"))), marks.Text); len(p) != 0 {
		t.Errorf("%v", p)
	}
}

func TestTheLimitCheckCatchesEveryBreach(t *testing.T) {
	long := func(n int) []abi.ChatSpan { return line(abi.ChatSpan{Text: strings.Repeat("a", n)}) }
	ok := message(long(4096))
	ok.Buttons = [][]abi.ChatButton{make([]abi.ChatButton, 8)}
	if b := limitBreaches(ok, platform); len(b) != 0 {
		t.Fatal(b)
	}
	over := message(long(4097))
	if b := limitBreaches(over, platform); len(b) != 1 {
		t.Fatal(b)
	}
	caption := message(long(1025))
	caption.Photo = &abi.ChatPhoto{Source: "x"}
	if b := limitBreaches(caption, platform); len(b) != 1 || !strings.Contains(b[0], "of 1024") {
		t.Fatal(b)
	}
	buttons := message(line(plain("x")))
	for range 13 {
		buttons.Buttons = append(buttons.Buttons, make([]abi.ChatButton, 8))
	}
	buttons.Buttons[0] = append(buttons.Buttons[0], abi.ChatButton{Data: strings.Repeat("d", 65)})
	if b := strings.Join(limitBreaches(buttons, platform), "|"); b != "9 buttons in a row|65 bytes of data on \"\"|105 buttons" {
		t.Fatal(b)
	}
}

func TestTheVocabularyAndHandleChecksCatchStrays(t *testing.T) {
	m := message(line(plain("🔄 k7m2 "), code("k7m2"), plain(" ····")))
	if p := misplacedMarks(m, marks.Emoji, "help"); len(p) != 1 || !strings.Contains(p[0], "action.refresh") {
		t.Errorf("%v", p)
	}
	if p := misplacedMarks(m, marks.Emoji, "status"); len(p) != 0 {
		t.Errorf("%v", p)
	}
	if p := looseHandles(m, map[string]bool{"k7m2": true, noHandle: true}); len(p) != 2 {
		t.Errorf("%v", p)
	}
}
