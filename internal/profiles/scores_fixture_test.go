// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package profiles

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/parse"
)

var update = flag.Bool("update", false, "rewrite the profile score fixture")

const scoresFixture = "testdata/profile-scores.json"

// scoreFixture is what the browser's profile scoring is checked against:
// the test endpoint's results for a set of titles, the profile documents the
// browser reads, and the engine's answer for every title and profile.
type scoreFixture struct {
	Profiles []decide.ProfileDoc `json:"profiles"`
	Results  []TitleResult       `json:"results"`
	Expected []expectedScore     `json:"expected"`
}

type expectedScore struct {
	Title        string `json:"title"`
	Profile      string `json:"profile"`
	Total        int    `json:"total"`
	Rejected     bool   `json:"rejected"`
	BelowMinimum bool   `json:"belowMinimum"`
	Allowed      bool   `json:"allowed"`
	MeetsCutoff  bool   `json:"meetsCutoff"`
}

var musicTitles = []string{
	"Example Artist - First Album (2020) [FLAC]",
	"Example Artist - First Album (2020) [FLAC 24bit]",
	"Example Artist - Second Album [MP3 320kbps]",
	"Example Artist - Second Album (2018) [MP3 V0]",
	"Example Artist - Live at the Harbour (2019) [MP3 192]",
	"Various Artists - Summer Hits (2021) [AAC 256]",
	"Example Band - Discography (1999-2020) [FLAC]",
	"Example Band - Quiet Songs (2015) [ALAC]",
	"Example Band - Quiet Songs (2015) WEB FLAC-GRP",
	"Example Band - Loud Songs (2016)",
}

// fixtureFormats are the formats the fixture's profiles score.
var fixtureFormats = []decide.FormatDoc{
	{Name: "Ultra HD", Conditions: []decide.ConditionDoc{{Kind: decide.CondResolution, Values: []string{"2160"}}}},
	{Name: "Web", Conditions: []decide.ConditionDoc{{Kind: decide.CondSource, Values: []string{"webdl", "webrip"}}}},
	{Name: "HEVC", Conditions: []decide.ConditionDoc{{Kind: decide.CondCodec, Values: []string{"h265"}}}},
	{Name: "HDR", Conditions: []decide.ConditionDoc{{Kind: decide.CondHDR, Values: []string{"hdr10", "dv"}}}},
	{Name: "No Group", Conditions: []decide.ConditionDoc{{Kind: decide.CondGroup, Pattern: "^GROUP$"}}},
}

// fixtureTitles are the first 100 titles of the parser corpus and the music titles.
func fixtureTitles(t *testing.T) []string {
	t.Helper()
	f, err := os.Open("../parse/testdata/corpus.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []string
	sc := bufio.NewScanner(f)
	for sc.Scan() && len(out) < 100 {
		if line := sc.Text(); line != "" && !strings.HasPrefix(line, "#") {
			out = append(out, strings.SplitN(line, "|", 2)[0])
		}
	}
	return append(out, musicTitles...)
}

// fixtureProfiles are the built-in profiles with format scores set: a
// rejecting format, a minimum and a cutoff score among them.
func fixtureProfiles(keys map[string]string) []decide.ProfileDoc {
	var out []decide.ProfileDoc
	cat := decide.CurrentCatalog()
	for i, p := range append(cat.Builtins(domain.KindMovie), cat.Builtins(domain.KindMusic)...) {
		d := p.Doc()
		ladder, kinds := "video", []domain.MediaKind{domain.KindTV, domain.KindMovie}
		if p.Serves(domain.KindMusic) {
			ladder, kinds = "music", []domain.MediaKind{domain.KindMusic}
		}
		d.Key, d.Name, d.Kinds = ladder+strings.ReplaceAll(d.Key, "-", ""), "Fixture "+d.Name, kinds
		d.Formats = []decide.ScoreDoc{{Format: keys["Ultra HD"], Score: 100 + i}, {Format: keys["Web"], Score: 25},
			{Format: keys["HEVC"], Score: -10 * i}, {Format: keys["HDR"], Score: 40}}
		switch i % 3 {
		case 0:
			d.Formats = append(d.Formats, decide.ScoreDoc{Format: keys["No Group"], Score: -5, Reject: true})
			d.MinFormatScore = 10
		case 1:
			d.CutoffFormatScore = 60
		}
		out = append(out, d)
	}
	return out
}

func buildScoreFixture(t *testing.T) scoreFixture {
	t.Helper()
	s, _ := newService(t, newRepo(), nil)
	keys := map[string]string{}
	for _, f := range fixtureFormats {
		row, err := s.CreateFormat(context.Background(), f)
		if err != nil {
			t.Fatal(err)
		}
		keys[f.Name] = row.Key
	}
	fx := scoreFixture{Profiles: fixtureProfiles(keys)}
	for titles := fixtureTitles(t); len(titles) > 0; titles = titles[min(len(titles), maxTestTitles):] {
		res, err := s.Test(TestRequest{Titles: titles[:min(len(titles), maxTestTitles)]})
		if err != nil {
			t.Fatal(err)
		}
		fx.Results = append(fx.Results, res...)
	}
	for _, d := range fx.Profiles {
		p, errs := decide.CompileProfile(d, decide.CurrentCatalog().FormatMap())
		if len(errs) > 0 {
			t.Fatalf("%s: %v", d.Key, errs)
		}
		for _, r := range fx.Results {
			fx.Expected = append(fx.Expected, engineScore(p, r.Title))
		}
	}
	return fx
}

// engineScore is the decision engine's reading of a title under a profile.
func engineScore(p decide.QualityProfile, title string) expectedScore {
	spec := p.Spec()
	total, matched := p.Score(decide.TitleSubject(title))
	q, _ := decide.QualityOf(parse.ParseRelease(title))
	if p.Serves(domain.KindMusic) {
		q, _ = decide.AudioQualityOf(parse.ParseMusic(title))
	}
	rank, allowed := p.Rank(q.ID)
	cut, _ := p.Rank(spec.Cutoff)
	return expectedScore{Title: title, Profile: spec.Key, Total: total,
		Rejected:     slices.ContainsFunc(matched, func(m decide.MatchedFormat) bool { return m.Reject }),
		BelowMinimum: total < spec.MinFormatScore, Allowed: allowed,
		MeetsCutoff: allowed && rank >= cut && total >= spec.CutoffFormatScore}
}

func TestProfileScoreFixtureIsCurrent(t *testing.T) {
	fx := buildScoreFixture(t)
	if len(fx.Results) != 110 || len(fx.Profiles) < 2 {
		t.Fatalf("%d titles, %d profiles", len(fx.Results), len(fx.Profiles))
	}
	var spread [5]int
	for _, e := range fx.Expected {
		for i, b := range []bool{e.Rejected, e.BelowMinimum, e.Allowed, e.MeetsCutoff, !e.Allowed} {
			if b {
				spread[i]++
			}
		}
	}
	for i, n := range spread {
		if n == 0 {
			t.Errorf("the fixture covers every outcome: none for case %d", i)
		}
	}
	got, err := json.MarshalIndent(fx, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	if *update {
		if err := os.WriteFile(scoresFixture, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(scoresFixture)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("%s is stale: run the profiles tests with -update (%v)", scoresFixture, err)
	}
}
