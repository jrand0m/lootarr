// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package calendar

import (
	"bufio"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/tv"
)

// Words of the feed: release date types and statuses as people read them.
var (
	releaseWords = map[string]string{InCinemas: "In cinemas", DigitalRelease: "Digital release", PhysicalRelease: "Physical release"}
	statusWords  = map[Status]string{StatusWanted: "Wanted", StatusQueued: "Queued", StatusHasFile: "On disk", StatusNotAvailable: "Not available yet"}
)

const (
	stampLayout = "20060102T150405Z"
	dateLayout  = "20060102"
)

// RenderICS writes the entries as one iCalendar document: episodes at
// their air time in UTC for their runtime, movie releases as all-day
// events; lines end in CRLF and fold at 75 octets (pure).
func RenderICS(w io.Writer, entries []Entry, now time.Time) error {
	b := bufio.NewWriter(w)
	line := func(s string) {
		_, _ = b.WriteString(fold(s))
		_, _ = b.WriteString("\r\n")
	}
	line("BEGIN:VCALENDAR")
	line("VERSION:2.0")
	line("PRODID:-//lootarr//calendar//EN")
	line("CALSCALE:GREGORIAN")
	line("X-WR-CALNAME:lootarr")
	stamp := now.UTC().Format(stampLayout)
	for _, e := range entries {
		line("BEGIN:VEVENT")
		line("UID:" + e.ID + "@lootarr")
		line("DTSTAMP:" + stamp)
		for _, l := range when(e) {
			line(l)
		}
		line("SUMMARY:" + escape(summary(e)))
		line("CATEGORIES:" + categories[e.Kind])
		line("DESCRIPTION:" + escape(statusWords[e.Status]))
		line("END:VEVENT")
	}
	line("END:VCALENDAR")
	return b.Flush()
}

// when is an event's start and end: all-day releases end the next day;
// episodes end after their runtime (the usual runtime when unknown).
func when(e Entry) []string {
	if e.AllDay {
		return []string{"DTSTART;VALUE=DATE:" + e.At.Format(dateLayout), "DTEND;VALUE=DATE:" + e.At.AddDate(0, 0, 1).Format(dateLayout)}
	}
	runtime := e.RuntimeMin
	if runtime <= 0 {
		runtime = tv.DefaultRuntime
	}
	start := e.At.UTC()
	return []string{"DTSTART:" + start.Format(stampLayout), "DTEND:" + start.Add(time.Duration(runtime)*time.Minute).Format(stampLayout)}
}

func summary(e Entry) string {
	if e.Kind == domain.KindMovie {
		return e.Title + " (" + releaseWords[e.DateType] + ")"
	}
	return e.Title + " – " + e.Detail
}

// categories names each kind the calendar shows as a calendar app category.
var categories = map[domain.MediaKind]string{domain.KindMovie: "Movies", domain.KindTV: "TV"}

var escaper = strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\r\n", `\n`, "\n", `\n`)

// escape makes text safe for an iCalendar TEXT value.
func escape(s string) string { return escaper.Replace(s) }

// fold splits a content line into lines of at most 75 octets, each
// continuation starting with one space, never inside a UTF-8 sequence (a
// cut steps back at most to the start of one sequence, so bytes that are not
// UTF-8 still fold).
func fold(s string) string {
	var b strings.Builder
	limit := 75
	for len(s) > limit {
		cut := limit
		for cut > limit-utf8.UTFMax+1 && !startsRune(s[cut]) {
			cut--
		}
		b.WriteString(s[:cut] + "\r\n ")
		s, limit = s[cut:], 74
	}
	b.WriteString(s)
	return b.String()
}

// startsRune reports whether b begins a UTF-8 sequence (is no continuation byte).
func startsRune(b byte) bool { return b&0xC0 != 0x80 }
