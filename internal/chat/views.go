// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"fmt"
	"strings"

	"github.com/jrand0m/lootarr/internal/chat/marks"
	"github.com/jrand0m/lootarr/internal/display"
	"github.com/jrand0m/lootarr/internal/plaintext"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// maxSpan bounds any one piece of text in a message (titles, reasons).
const maxSpan = 120

// Every text that reaches a message goes through one of these: cleaned by
// lootarr's plain-text rules and tagged with one style from the closed set.
func plain(s string) abi.ChatSpan { return abi.ChatSpan{Text: plaintext.Clean(s, maxSpan, false)} }
func bold(s string) abi.ChatSpan {
	return abi.ChatSpan{Text: plaintext.Clean(s, maxSpan, false), Style: abi.StyleBold}
}
func code(s string) abi.ChatSpan {
	return abi.ChatSpan{Text: plaintext.Clean(s, maxSpan, false), Style: abi.StyleCode}
}

func message(lines ...[]abi.ChatSpan) abi.ChatMessage { return abi.ChatMessage{Lines: lines} }

func line(spans ...abi.ChatSpan) []abi.ChatSpan { return spans }

// blank is an empty line: a paragraph break.
func blank() []abi.ChatSpan { return []abi.ChatSpan{} }

func say(text string) abi.ChatMessage { return message(line(plain(text))) }

// broken answers a button whose stored action cannot be used.
func (c *conv) broken() abi.ChatMessage {
	return warnSay(c.family, "This button is broken; send the command again.")
}

var commandHelp = [][2]string{
	{"/search TEXT", "find movies, series and music to add"},
	{"/movie TEXT", "find a movie"},
	{"/tv TEXT", "find a series"},
	{"/music TEXT", "find an artist or album"},
	{"/status", "what the download clients are doing"},
	{"/info HANDLE", "one download's card: its facts and what you can do with it"},
	{"/pause HANDLE", "pause one of lootarr's downloads"},
	{"/resume HANDLE", "resume a paused download"},
	{"/prioritise HANDLE", "put a download first and rescue it when it starves (also /priority, /prio; text works too)"},
	{"/remove TEXT", "remove something from lootarr"},
	{"/cleanup", "clear finished and given-up torrents out of the download client, group by group"},
	{"/health", "what needs a look"},
	{"/pair CODE", "pair this account with a code from lootarr"},
	{"/unpair", "stop using the bot from this account"},
	{"/help", "this list"},
}

// helpMessage lists the commands, then the legend of the status marks.
func helpMessage(f marks.Family) abi.ChatMessage {
	m := commandsMessage("lootarr")
	m.Lines = append(m.Lines, line(plain("Marks:")), legendLine(f))
	return m
}

// commandsMessage is head, then each command as a paragraph: the command
// in code on its own line, what it does on the next, an empty line after.
func commandsMessage(head string) abi.ChatMessage {
	m := message(line(bold(head)), blank())
	for _, c := range commandHelp {
		m.Lines = append(m.Lines, line(code(c[0])), line(plain(c[1])), blank())
	}
	return m
}

// greeting is the command list with another head and, in place of the
// legend, a pointer to /help for what the marks mean.
func greeting(head string) abi.ChatMessage {
	m := commandsMessage(head)
	m.Lines = append(m.Lines, line(plain("Send /help to see what the marks mean.")))
	return m
}

func helloMessage() abi.ChatMessage { return greeting("Hello from lootarr") }

func privateMessage() abi.ChatMessage {
	return message(line(plain("This bot is private. To use it, open its page in lootarr, press Pair a phone and send the code here as")),
		line(code("/pair CODE")))
}

// torrent is one download as list_client_torrents answers it.
type torrent struct {
	Name     string  `json:"name"`
	State    string  `json:"state"`
	Progress float64 `json:"progress"`
	Speed    int64   `json:"speed"`
	UpSpeed  int64   `json:"upSpeed"`
	ETA      int64   `json:"eta"`
	Kind     string  `json:"kind"`
	// Downloads lootarr grabbed carry their id, handle and picture.
	DownloadID int64            `json:"downloadId"`
	Handle     string           `json:"handle"`
	Picture    string           `json:"picture"`
	Paused     bool             `json:"paused"`
	Stale      bool             `json:"stale"`
	Display    *display.Display `json:"display"`
}

// torrentStatus is one page of the clients' torrents with totals over all.
type torrentStatus struct {
	Items       []torrent      `json:"items"`
	Total       int            `json:"total"`
	Counts      map[string]int `json:"counts"`
	DownSpeed   int64          `json:"downSpeed"`
	UpSpeed     int64          `json:"upSpeed"`
	Unreachable []string       `json:"unreachable"`
}

// kindPrefix is a media kind's mark and a space; "" for no known kind.
func kindPrefix(kind string, f marks.Family) string {
	if _, ok := kindKeys[kind]; !ok {
		return ""
	}
	return kindMark(kind, f) + " "
}

// statusMessage is the brief torrent view: a summary line over everything,
// one line per listed torrent as many as fit within limit, how many more
// there are and, when a client could not be reached, that its part is the
// last known state; shown is how many of the items it lists.
func statusMessage(st torrentStatus, f marks.Family, limit int) (m abi.ChatMessage, shown int) {
	if st.Total == 0 && len(st.Unreachable) == 0 {
		return say("No torrents in the download clients"), 0
	}
	lines := make([][]abi.ChatSpan, 0, len(st.Items))
	for _, t := range st.Items {
		lines = append(lines, renderLine(lineOf(t), f))
	}
	var tail [][]abi.ChatSpan
	if len(st.Unreachable) > 0 {
		tail = append(tail, line(plain(marks.Of(f, marks.NoteWarning)+" Last known state: cannot reach "+strings.Join(st.Unreachable, ", "))))
	}
	head := [][]abi.ChatSpan{summaryLine(st, f)}
	shown = fitCount(head, lines, tail, st.Total, limit)
	return message(assemble(head, lines[:shown], tail, st.Total)...), shown
}

// rate is a speed in decimal units.
func rate(bps int64) string {
	switch {
	case bps >= 1e12:
		return fmt.Sprintf("%.1f TB/s", float64(bps)/1e12)
	case bps >= 1e9:
		return fmt.Sprintf("%.1f GB/s", float64(bps)/1e9)
	case bps >= 1e6:
		return fmt.Sprintf("%.1f MB/s", float64(bps)/1e6)
	case bps >= 1e3:
		return fmt.Sprintf("%.0f kB/s", float64(bps)/1e3)
	}
	return fmt.Sprintf("%d B/s", bps)
}

// timeUnits are the units a time is written in, largest first; hours and
// minutes always take two digits.
var timeUnits = []struct {
	secs   int64
	format string
}{{604800, "%dw"}, {86400, "%dd"}, {3600, "%02dh"}, {60, "%02dm"}}

// eta is a time in whole minutes as its two largest units that are not
// zero, such as "2w 01m" or "09h 05m"; under a minute is "<1m".
func eta(s int64) string {
	var parts []string
	for _, u := range timeUnits {
		if n := s / u.secs; n > 0 && len(parts) < 2 {
			parts = append(parts, fmt.Sprintf(u.format, n))
		}
		s %= u.secs
	}
	if len(parts) == 0 {
		return "<1m"
	}
	return strings.Join(parts, " ")
}
