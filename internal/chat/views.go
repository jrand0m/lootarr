// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"fmt"
	"strings"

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

func say(text string) abi.ChatMessage { return message(line(plain(text))) }

var commandHelp = [][2]string{
	{"/search TEXT", "find movies, series and music to add"},
	{"/movie TEXT", "find a movie"},
	{"/tv TEXT", "find a series"},
	{"/music TEXT", "find an artist or album"},
	{"/remove TEXT", "remove something from lootarr"},
	{"/status", "what the download clients are doing"},
	{"/priority TEXT", "put a download first and rescue it when it starves"},
	{"/health", "what needs a look"},
	{"/pair CODE", "pair this account with a code from lootarr"},
	{"/unpair", "stop using the bot from this account"},
	{"/help", "this list"},
}

func helpMessage() abi.ChatMessage {
	m := message(line(bold("lootarr")), line(plain("Commands:")))
	for _, c := range commandHelp {
		m.Lines = append(m.Lines, line(code(c[0]), plain(" "+c[1])))
	}
	return m
}

func helloMessage() abi.ChatMessage {
	m := helpMessage()
	m.Lines[0] = line(bold("Hello from lootarr 👍"))
	return m
}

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

// stateOrder is the order states appear in the summary line; others are
// counted together.
var stateOrder = []string{"downloading", "seeding", "stalled", "queued", "completed", "failed"}

// kindMarks mark the downloads lootarr manages with their media kind.
var kindMarks = map[string]string{"movie": "🎬 ", "tv": "📺 ", "music": "🎵 ", "book": "📚 "}

// statusMessage is the brief torrent view: a summary line over everything,
// one line per listed torrent, how many more there are and, when a client
// could not be reached, that its part is the last known state.
func statusMessage(st torrentStatus) abi.ChatMessage {
	if st.Total == 0 && len(st.Unreachable) == 0 {
		return say("No torrents in the download clients")
	}
	m := message(line(bold(summary(st))))
	for _, t := range st.Items {
		m.Lines = append(m.Lines, line(plain(kindMarks[t.Kind]), bold(t.Name), plain(" · "+facts(t))))
	}
	if more := st.Total - len(st.Items); more > 0 {
		m.Lines = append(m.Lines, line(plain(fmt.Sprintf("+%d more", more))))
	}
	if len(st.Unreachable) > 0 {
		m.Lines = append(m.Lines, line(plain("⚠️ Last known state: cannot reach "+strings.Join(st.Unreachable, ", "))))
	}
	return m
}

func summary(st torrentStatus) string {
	var parts []string
	shown := 0
	for _, state := range stateOrder {
		if n := st.Counts[state]; n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, state))
			shown += n
		}
	}
	if rest := st.Total - shown; rest > 0 {
		parts = append(parts, fmt.Sprintf("%d other", rest))
	}
	if st.DownSpeed > 0 {
		parts = append(parts, "↓ "+rate(st.DownSpeed))
	}
	if st.UpSpeed > 0 {
		parts = append(parts, "↑ "+rate(st.UpSpeed))
	}
	if len(parts) == 0 {
		return "No torrents listed"
	}
	return strings.Join(parts, " · ")
}

func facts(t torrent) string {
	parts := []string{fmt.Sprintf("%d%%", int(t.Progress*100+0.5))}
	if t.Speed > 0 {
		parts = append(parts, rate(t.Speed))
	}
	if t.State == "seeding" && t.UpSpeed > 0 {
		parts = append(parts, "↑ "+rate(t.UpSpeed))
	}
	if t.ETA > 0 && t.State != "seeding" {
		parts = append(parts, eta(t.ETA))
	}
	return strings.Join(append(parts, t.State), " · ")
}

// rate is a speed in decimal units.
func rate(bps int64) string {
	switch {
	case bps >= 1e9:
		return fmt.Sprintf("%.1f GB/s", float64(bps)/1e9)
	case bps >= 1e6:
		return fmt.Sprintf("%.1f MB/s", float64(bps)/1e6)
	case bps >= 1e3:
		return fmt.Sprintf("%.0f kB/s", float64(bps)/1e3)
	}
	return fmt.Sprintf("%d B/s", bps)
}

// eta is a remaining time, two units at most.
func eta(s int64) string {
	switch {
	case s >= 86400:
		return fmt.Sprintf("%dd %dh", s/86400, s%86400/3600)
	case s >= 3600:
		return fmt.Sprintf("%dh %dm", s/3600, s%3600/60)
	case s >= 60:
		return fmt.Sprintf("%dm", s/60)
	}
	return fmt.Sprintf("%ds", s)
}
