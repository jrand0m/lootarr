// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package calendar

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/tv"
)

var update = flag.Bool("update", false, "rewrite the iCalendar golden files")

func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("%s differs (run with -update to rewrite):\n%q", name, got)
	}
}

func feedEntries() []Entry {
	airs := time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC)
	return []Entry{
		{ID: "episode-301", Kind: domain.KindTV, Title: "Series", Detail: "S02E05 · The Title", At: airs, DateType: Airs, Status: StatusNotAvailable, RuntimeMin: 45},
		{ID: "episode-302", Kind: domain.KindTV, Title: `Back\slash; semi, comma`, Detail: "S02E06 · Line one\nline two", At: airs.Add(time.Hour),
			DateType: Airs, Status: StatusQueued},
		{ID: "episode-303", Kind: domain.KindTV, Title: "Über Ünïcödé Sërïës wïth à vêry lõng nämé thät fõlds", Detail: "S01E01 · Ça va être très long à lire",
			At: airs.Add(2 * time.Hour), DateType: Airs, Status: StatusHasFile, RuntimeMin: 22},
		{ID: "movie-7-digital", Kind: domain.KindMovie, Title: "Movie", At: time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC), AllDay: true,
			DateType: DigitalRelease, Status: StatusWanted},
		{ID: "movie-8-inCinemas", Kind: domain.KindMovie, Title: "Other", At: time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC), AllDay: true,
			DateType: InCinemas, Status: StatusNotAvailable},
		{ID: "movie-8-physical", Kind: domain.KindMovie, Title: "Other", At: time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC), AllDay: true,
			DateType: PhysicalRelease, Status: StatusHasFile},
	}
}

func TestRenderICSMatchesTheGoldenFeed(t *testing.T) {
	var b bytes.Buffer
	if err := RenderICS(&b, feedEntries(), time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	golden(t, "feed.ics", b.Bytes())
	for _, line := range strings.SplitAfter(b.String(), "\r\n") {
		if line == "" {
			continue
		}
		if !strings.HasSuffix(line, "\r\n") || len(line)-2 > 75 || !utf8.ValidString(line) || strings.Contains(strings.TrimSuffix(line, "\r\n"), "\n") {
			t.Fatalf("line %q", line)
		}
	}
	b.Reset()
	if err := RenderICS(&b, nil, time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	golden(t, "empty.ics", b.Bytes())
}

func TestFoldKeepsUTF8SequencesWhole(t *testing.T) {
	line := "X:" + strings.Repeat("é", 80)
	folded := fold(line)
	parts := strings.Split(folded, "\r\n ")
	for i, p := range parts {
		limit := 75
		if i > 0 {
			limit = 74
		}
		if len(p) > limit || !utf8.ValidString(p) {
			t.Fatalf("part %d: %d octets %q", i, len(p), p)
		}
	}
	if strings.Join(parts, "") != line || len(parts[0]) != 74 {
		t.Fatalf("%q", folded)
	}
	if fold("SHORT:x") != "SHORT:x" || fold(strings.Repeat("a", 75)) != strings.Repeat("a", 75) {
		t.Fatal("short lines stay whole")
	}
	if got := fold(strings.Repeat("a", 76)); got != strings.Repeat("a", 75)+"\r\n a" {
		t.Fatalf("%q", got)
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, os.ErrClosed }

func TestRenderICSReportsAWriteFailure(t *testing.T) {
	if err := RenderICS(failWriter{}, nil, time.Now()); err == nil {
		t.Fatal("no error")
	}
}

func TestWhenEndsAfterTheRuntimeOrTheUsualOne(t *testing.T) {
	at := time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC)
	for runtime, end := range map[int]string{1: "DTEND:20261209T020100Z", 0: at.Add(tv.DefaultRuntime * time.Minute).Format("DTEND:20060102T150405Z")} {
		if got := when(Entry{At: at, RuntimeMin: runtime}); got[1] != end {
			t.Fatalf("runtime %d: %v", runtime, got)
		}
	}
}

func TestFoldSteppingBackStopsAtOneSequence(t *testing.T) {
	cont := strings.Repeat("\x80", 80)
	if got := fold("X:" + cont); got != ("X:" + cont[:70] + "\r\n " + cont[70:]) {
		t.Fatalf("%q", got)
	}
	line := strings.Repeat("a", 72) + "\U0001F600" + "b"
	if got := fold(line); got != strings.Repeat("a", 72)+"\r\n \U0001F600b" {
		t.Fatalf("%q", got)
	}
}
