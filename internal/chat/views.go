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
	{"/status", "what is downloading"},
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

// download is one queue entry as get_queue answers it.
type download struct {
	Title    string  `json:"title"`
	State    string  `json:"state"`
	Progress float64 `json:"progress"`
	Speed    int64   `json:"speed"`
	ETA      int64   `json:"eta"`
}

// stateOrder is the order states appear in the summary line.
var stateOrder = []string{"downloading", "queued", "stalled", "completed", "import-pending", "importing", "import-blocked", "failed"}

// statusMessage is the brief queue view: a summary line, one line per
// download and, when the queue may be stale, which client is unreachable.
func statusMessage(items []download, more bool, unreachable []string) abi.ChatMessage {
	m := message(line(bold(summary(items))))
	for _, d := range items {
		m.Lines = append(m.Lines, line(bold(d.Title), plain(" · "+facts(d))))
	}
	if more {
		m.Lines = append(m.Lines, line(plain("… more in lootarr")))
	}
	if len(unreachable) > 0 {
		m.Lines = append(m.Lines, line(plain("⚠️ Last known state: cannot reach "+strings.Join(unreachable, ", "))))
	}
	return m
}

func summary(items []download) string {
	if len(items) == 0 {
		return "Nothing in the queue"
	}
	counts := map[string]int{}
	var speed int64
	for _, d := range items {
		counts[d.State]++
		speed += d.Speed
	}
	var parts []string
	shown := 0
	for _, st := range stateOrder {
		if n := counts[st]; n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, st))
			shown += n
		}
	}
	if rest := len(items) - shown; rest > 0 {
		parts = append(parts, fmt.Sprintf("%d other", rest))
	}
	if speed > 0 {
		parts = append(parts, "⬇️ "+rate(speed))
	}
	return strings.Join(parts, " · ")
}

func facts(d download) string {
	parts := []string{fmt.Sprintf("%d%%", int(d.Progress*100+0.5))}
	if d.Speed > 0 {
		parts = append(parts, rate(d.Speed))
	}
	if d.ETA > 0 {
		parts = append(parts, eta(d.ETA))
	}
	return strings.Join(append(parts, d.State), " · ")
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
