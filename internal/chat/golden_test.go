// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/chat/marks"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// The bot's messages are rendered for named samples in both families and
// kept as fixtures in testdata/messages; the message previews read the
// same files, so they show exactly what the bot sends.

var updateFixtures = flag.Bool("update", false, "rewrite the message fixtures")

const fixtureDir = "testdata/messages"

// msgFixture is one rendered message as the previews read it.
type msgFixture struct {
	Type    string          `json:"type"`
	Sample  string          `json:"sample"`
	Family  marks.Family    `json:"family"`
	Title   string          `json:"title"`
	Breach  bool            `json:"breach"`
	Limits  limits          `json:"limits"`
	Message abi.ChatMessage `json:"message"`
}

// sample is a named input of one message type; render produces the
// message through the real views for a family.
type sample struct {
	typ, name, title string
	breach           bool // built to go over a platform limit
	render           func(t *testing.T, f marks.Family) abi.ChatMessage
}

// sampleSets are every message type's samples.
var sampleSets []func() []sample

func allSamples() []sample {
	var out []sample
	for _, set := range sampleSets {
		out = append(out, set()...)
	}
	return out
}

func (s sample) file(f marks.Family) string {
	return s.typ + "--" + s.name + "--" + string(f) + ".json"
}

// rendered renders a sample with stable button tokens and no picture bytes.
func (s sample) rendered(t *testing.T, f marks.Family) msgFixture {
	t.Helper()
	old := randReader
	randReader = rand.NewChaCha8([32]byte{byte(len(s.name)), 'l', 'o', 'o', 't'})
	defer func() { randReader = old }()
	m := s.render(t, f)
	if m.Photo != nil {
		m.Photo = &abi.ChatPhoto{Source: m.Photo.Source, Keep: m.Photo.Keep}
	}
	return msgFixture{Type: s.typ, Sample: s.name, Family: f, Title: s.title, Breach: s.breach, Limits: platform, Message: m}
}

func encodeFixture(fx msgFixture) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	err := enc.Encode(fx)
	return b.Bytes(), err
}

var families = []marks.Family{marks.Emoji, marks.Text}

// TestMessageFixtures fails on a fixture that no longer matches what the
// bot renders, a missing one and one no sample produces; -update rewrites
// them.
func TestMessageFixtures(t *testing.T) {
	want := map[string][]byte{}
	for _, s := range allSamples() {
		for _, f := range families {
			b, err := encodeFixture(s.rendered(t, f))
			if err != nil {
				t.Fatal(err)
			}
			want[s.file(f)] = b
		}
	}
	if *updateFixtures {
		writeFixtures(t, want)
		return
	}
	var problems []string
	for name, b := range want {
		got, err := os.ReadFile(filepath.Join(fixtureDir, name))
		switch {
		case err != nil:
			problems = append(problems, "missing "+name)
		case !bytes.Equal(got, b):
			problems = append(problems, "stale "+name)
		}
	}
	for _, name := range fixtureFiles(t) {
		if _, ok := want[name]; !ok {
			problems = append(problems, "orphaned "+name)
		}
	}
	if len(problems) > 0 {
		slices.Sort(problems)
		t.Fatalf("message fixtures out of date (run: just fixtures update chat):\n%s", strings.Join(problems, "\n"))
	}
}

func writeFixtures(t *testing.T, want map[string][]byte) {
	t.Helper()
	if err := os.MkdirAll(fixtureDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range fixtureFiles(t) {
		if _, ok := want[name]; !ok {
			if err := os.Remove(filepath.Join(fixtureDir, name)); err != nil {
				t.Fatal(err)
			}
		}
	}
	for name, b := range want {
		if err := os.WriteFile(filepath.Join(fixtureDir, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// fixtureFiles are the fixture files on disk.
func fixtureFiles(t *testing.T) []string {
	t.Helper()
	names, err := filepath.Glob(filepath.Join(fixtureDir, "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	for i, n := range names {
		names[i] = filepath.Base(n)
	}
	return names
}

// readFixtures reads every fixture on disk.
func readFixtures(t *testing.T) []msgFixture {
	t.Helper()
	var out []msgFixture
	for _, name := range fixtureFiles(t) {
		b, err := os.ReadFile(filepath.Join(fixtureDir, name))
		if err != nil {
			t.Fatal(err)
		}
		var fx msgFixture
		if err := json.Unmarshal(b, &fx); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		out = append(out, fx)
	}
	return out
}

// breachSamples are built to go over the platform's limits so the
// previews can show how a breach is flagged; the bot never sends them.
func breachSamples() []sample {
	return []sample{
		{typ: "status", name: "breach-buttons", title: "Status · over the button limits", breach: true,
			render: func(t *testing.T, f marks.Family) abi.ChatMessage {
				m := renderStatus(t, f, mixedStatus(), abi.ChatSetup{})
				wide := make([]abi.ChatButton, 0, platform.RowButtons+1)
				for i := range platform.RowButtons + 1 {
					wide = append(wide, abi.ChatButton{Label: fmt.Sprint(i + 1), Data: dataPrefix + strings.Repeat("A", 16)})
				}
				m.Buttons = append([][]abi.ChatButton{wide}, m.Buttons...)
				for len(labels(m)) <= platform.Buttons {
					m.Buttons = append(m.Buttons, wide[:4])
				}
				m.Buttons = append(m.Buttons, []abi.ChatButton{{Label: "Too much data", Data: dataPrefix + strings.Repeat("A", platform.DataBytes)}})
				return m
			}},
		{typ: "status", name: "breach-text", title: "Status · over the text limit", breach: true,
			render: func(t *testing.T, f marks.Family) abi.ChatMessage {
				st := mixedStatus()
				var lines [][]abi.ChatSpan
				for linesLen(lines) <= platform.Text {
					for _, it := range st.Items {
						lines = append(lines, renderLine(lineOf(it), f))
					}
				}
				return message(fitLines([][]abi.ChatSpan{summaryLine(st, f)}, lines, nil, st.Total, 1<<20)...)
			}},
	}
}

func init() { sampleSets = append(sampleSets, breachSamples) }
