// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chatbot

import (
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// HTML renders a platform-neutral message as HTML-formatted message text,
// the only way a chat module should turn lootarr's text into markup: every
// character of every span is escaped, and the only tags written are <b>,
// <i> and <code> for the closed set of styles (an unknown style is plain).
//
// limit bounds the visible characters (escapes count as one). When the lines
// do not fit, whole lines are kept and a "… and N more" line ends the text;
// a first line that alone is too long is cut with "…". cut is the number of
// lines not shown in full.
func HTML(m abi.ChatMessage, limit int) (text string, cut int) {
	if len(m.Lines) == 0 {
		return "…", 0
	}
	n := len(m.Lines)
	keep := fitting(m.Lines, limit)
	if keep == n {
		return joinLines(m.Lines), 0
	}
	if keep == 0 {
		return truncated(m.Lines[0], limit), n
	}
	return joinLines(m.Lines[:keep]) + "\n" + more(n-keep), n - keep
}

// fitting is how many leading lines fit in limit, with room for the "more"
// line when not all of them fit.
func fitting(lines [][]abi.ChatSpan, limit int) int {
	if lengthOf(lines) <= limit {
		return len(lines)
	}
	return keepWithMore(lines[:len(lines)-1], len(lines), limit)
}

// keepWithMore drops lines from the end of shown until the "more" line fits.
func keepWithMore(shown [][]abi.ChatSpan, total, limit int) int {
	for k := len(shown); k > 0; k-- {
		if lengthOf(shown[:k])+1+utf8.RuneCountInString(more(total-k)) <= limit {
			return k
		}
	}
	return 0
}

func lengthOf(lines [][]abi.ChatSpan) int {
	n := len(lines) - 1
	for _, l := range lines {
		n += visible(l)
	}
	return n
}

func more(n int) string { return "… and " + strconv.Itoa(n) + " more" }

func visible(line []abi.ChatSpan) int {
	n := 0
	for _, s := range line {
		n += utf8.RuneCountInString(s.Text)
	}
	return n
}

func joinLines(lines [][]abi.ChatSpan) string {
	parts := make([]string, len(lines))
	for i, l := range lines {
		parts[i] = renderLine(l)
	}
	return strings.Join(parts, "\n")
}

func renderLine(line []abi.ChatSpan) string {
	var b strings.Builder
	for _, s := range line {
		if s.Style == abi.StyleLink {
			link(&b, s.URL, s.Text)
			continue
		}
		span(&b, s.Style, s.Text)
	}
	return b.String()
}

// link writes text as a link to u when u is safe, else as plain text.
func link(b *strings.Builder, u, text string) {
	if !SafeURL(u) {
		b.WriteString(Escape(text))
		return
	}
	b.WriteString(`<a href="` + Escape(u) + `">` + Escape(text) + "</a>")
}

// maxURL bounds the length of a link or button address.
const maxURL = 1024

// SafeURL reports whether u may be a link or button address: an https URL
// with a host, no user part, no spaces or control characters, and at most
// maxURL bytes long.
func SafeURL(u string) bool {
	if len(u) > maxURL || strings.Contains(u, " ") { // url.Parse refuses control characters, not spaces
		return false
	}
	p, err := url.Parse(u)
	return err == nil && p.Scheme == "https" && p.Host != "" && p.User == nil
}

// truncated renders line cut to max-1 visible characters plus "…".
func truncated(line []abi.ChatSpan, limit int) string {
	var b strings.Builder
	left := limit - 1
	for _, s := range line {
		r := []rune(s.Text)
		if len(r) > left {
			r = r[:max(left, 0)]
		}
		span(&b, s.Style, string(r))
		left -= len(r)
		if left <= 0 {
			break
		}
	}
	return b.String() + "…"
}

var tags = map[string]string{abi.StyleBold: "b", abi.StyleItalic: "i", abi.StyleCode: "code"}

func span(b *strings.Builder, style, text string) {
	tag, styled := tags[style]
	if styled {
		b.WriteString("<" + tag + ">")
	}
	b.WriteString(Escape(text))
	if styled {
		b.WriteString("</" + tag + ">")
	}
}

var escaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")

// Escape makes text safe inside HTML message text and attribute values.
func Escape(text string) string { return escaper.Replace(text) }
