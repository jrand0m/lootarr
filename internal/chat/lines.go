// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jrand0m/lootarr/internal/chat/marks"
	"github.com/jrand0m/lootarr/internal/display"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// The one download line every message that names a download uses (pure):
// status mark, kind mark, progress bar, handle · name · time left · speed.

// dlLine is one download as a line shows it.
type dlLine struct {
	Kind     string // movie | tv | music | book; "" for a torrent lootarr did not grab
	Name     string
	Progress float64
	ETA      int64 // seconds; 0 = unknown
	Speed    int64
	UpSpeed  int64
	Status   string // a status key of the vocabulary
	Handle   string
}

// lineOf is a client torrent's line.
func lineOf(t torrent) dlLine {
	name := display.FromRelease(t.Name, domain.MediaKind(t.Kind))
	if t.Display != nil {
		name = *t.Display
	}
	return dlLine{Kind: t.Kind, Name: name.String(), Progress: t.Progress, ETA: t.ETA, Speed: t.Speed, UpSpeed: t.UpSpeed,
		Status: statusOf(t.State, t.Paused, t.UpSpeed), Handle: t.Handle}
}

// finished are the states of a download whose data is all there.
var finished = []string{"completed", "seeding", "import-pending", "importing", "import-blocked", "imported"}

// flowing map the states of an unfinished download onto their status.
var flowing = map[string]string{"downloading": marks.StatusDownloading, "stalled": marks.StatusStalled, "queued": marks.StatusQueued}

// statusOf is a download's status: failed first; a finished download is
// seeding while it uploads, else completed; an unfinished one paused by hand
// is paused; any state not known reads as queued.
func statusOf(state string, paused bool, upSpeed int64) string {
	switch {
	case state == "failed":
		return marks.StatusFailed
	case state == "removed":
		return marks.StatusRemoved
	case slices.Contains(finished, state) && upSpeed > 0:
		return marks.StatusSeeding
	case slices.Contains(finished, state):
		return marks.StatusCompleted
	case paused:
		return marks.StatusPaused
	}
	if s, ok := flowing[state]; ok {
		return s
	}
	return marks.StatusQueued
}

// kindKeys map media kinds onto their marks; anything else is "other".
var kindKeys = map[string]string{"movie": marks.KindMovie, "tv": marks.KindSeries, "music": marks.KindMusic, "book": marks.KindBook}

func kindMark(kind string, f marks.Family) string {
	if k, ok := kindKeys[kind]; ok {
		return marks.Of(f, k)
	}
	return marks.Of(f, marks.KindOther)
}

// noHandle holds a handle's column on the line of a torrent lootarr did not
// grab, so the names of a list stay aligned.
const noHandle = "····"

// renderLine is a download's line, fixed-width parts first so a list reads
// as a table: status (by its mark alone, so the marks of a list stand in one
// column under the summary's), kind, bar and handle in code style, then the name, then the time left and speed only while it
// downloads.
func renderLine(l dlLine, f marks.Family) []abi.ChatSpan {
	sep := " " + marks.Of(f, marks.Separator) + " "
	h := l.Handle
	if h == "" {
		h = noHandle
	}
	spans := line(plain(marks.Of(f, l.Status)+" "+kindMark(l.Kind, f)+" "+marks.Bar(l.Progress, f)+" "), code(h), plain(sep), bold(l.Name))
	var tail []string
	if l.Status == marks.StatusDownloading && l.ETA > 0 {
		tail = append(tail, eta(l.ETA))
	}
	if l.Status == marks.StatusDownloading && l.Speed > 0 {
		tail = append(tail, rate(l.Speed))
	}
	if len(tail) > 0 {
		spans = append(spans, plain(sep+strings.Join(tail, sep)))
	}
	return spans
}

// summaryOrder are the counted states in the order the summary names them.
var summaryOrder = []string{"seeding", "downloading", "stalled", "queued", "paused", "completed", "failed"}

// summaryLine is the bold summary over every torrent: each count above
// zero as its status mark and the number, the rest as other, then the
// speeds. /help is the legend of the marks.
func summaryLine(st torrentStatus, f marks.Family) []abi.ChatSpan {
	var parts []string
	shown := 0
	for _, state := range summaryOrder {
		if n := st.Counts[state]; n > 0 {
			parts = append(parts, fmt.Sprintf("%s %d", marks.Of(f, "status."+state), n))
			shown += n
		}
	}
	if rest := st.Total - shown; rest > 0 {
		parts = append(parts, fmt.Sprintf("%d other", rest))
	}
	if st.DownSpeed > 0 {
		parts = append(parts, marks.Of(f, marks.SpeedDown)+" "+rate(st.DownSpeed))
	}
	if st.UpSpeed > 0 {
		parts = append(parts, marks.Of(f, marks.SpeedUp)+" "+rate(st.UpSpeed))
	}
	if len(parts) == 0 {
		return line(bold("No torrents listed"))
	}
	return line(abi.ChatSpan{Text: strings.Join(parts, " "+marks.Of(f, marks.Separator)+" "), Style: abi.StyleBold})
}

// legendLine names every status mark with its word.
func legendLine(f marks.Family) []abi.ChatSpan {
	parts := make([]string, 0, len(marks.Statuses))
	for _, s := range marks.Statuses {
		parts = append(parts, marks.Of(f, s)+" "+marks.Word(s))
	}
	parts = append(parts, marks.Of(f, marks.ActionMagnet)+" magnet link")
	return line(plain(strings.Join(parts, " "+marks.Of(f, marks.Separator)+" ")))
}

// fitLines is head, as many of lines as fit within limit (UTF-16 units),
// "+N more" for the rest of total, then tail.
func fitLines(head, lines, tail [][]abi.ChatSpan, total, limit int) [][]abi.ChatSpan {
	return assemble(head, lines[:fitCount(head, lines, tail, total, limit)], tail, total)
}

// fitCount is how many of lines fitLines keeps.
func fitCount(head, lines, tail [][]abi.ChatSpan, total, limit int) int {
	shown := len(lines)
	for shown > 0 && linesLen(assemble(head, lines[:shown], tail, total)) > limit {
		shown--
	}
	return shown
}

func assemble(head, lines, tail [][]abi.ChatSpan, total int) [][]abi.ChatSpan {
	out := slices.Concat(head, lines)
	if more := total - len(lines); more > 0 {
		out = append(out, line(plain(fmt.Sprintf("+%d more", more))))
	}
	return append(out, tail...)
}

// linesLen is the length of the text the lines make, one line per row.
func linesLen(lines [][]abi.ChatSpan) int {
	n := max(len(lines)-1, 0)
	for _, l := range lines {
		for _, s := range l {
			n += utf16Len(s.Text)
		}
	}
	return n
}

// warnSay and refusedSay are one-line answers with the warning or the
// refused mark.
func warnSay(f marks.Family, text string) abi.ChatMessage {
	return say(marks.Of(f, marks.NoteWarning) + " " + text)
}

func refusedSay(f marks.Family, text string) abi.ChatMessage {
	return say(marks.Of(f, marks.OutcomeRefused) + " " + text)
}
