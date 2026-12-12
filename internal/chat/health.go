// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/chat/marks"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/health"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

func (c *conv) health(ctx context.Context, u abi.ChatUpdate, _ string) (outcome, error) {
	m, err := c.healthReport(ctx, u, nil)
	return answer(u.ChatID, m), err
}

// healthReport reads health and renders it with a button per problem that
// has a fix; after, when set, opens it with how a fix went.
func (c *conv) healthReport(ctx context.Context, u abi.ChatUpdate, after *fixDone) (abi.ChatMessage, error) {
	var h healthView
	if err := c.call(ctx, "get_health", map[string]any{}, &h); err != nil {
		m := warnSay(c.family, "Cannot read lootarr's health right now: "+toolError(err))
		if after != nil {
			m.Lines = append([][]abi.ChatSpan{after.unread(c.family)}, m.Lines...)
		}
		return m, nil
	}
	look, waits := problemsOf(h, c.now(), c.family)
	m, fixes := healthMessage(look, waits, h.Link, c.family)
	if after != nil {
		m.Lines = append([][]abi.ChatSpan{after.result(look, c.family)}, m.Lines...)
	}
	v := c.view(ctx, u, "", action{})
	v.m = m
	v.fixButtons(fixes)
	return v.done()
}

// problem is one line of what needs a look: what it is about (with why in
// a few words), the line and whether a safe fix exists.
type problem struct {
	ref   fixRef
	line  []abi.ChatSpan
	fixes bool
}

// numbered is a problem with a fix and its number in the list.
type numbered struct {
	n   int
	ref fixRef
}

// problemsOf are the integrations and folders that need a look, then the
// media kinds in another mode, and apart the rate limits being waited out.
func problemsOf(h healthView, now time.Time, f marks.Family) (look []problem, waits [][]abi.ChatSpan) {
	look, waits = integrationLines(h.Integrations, now, f)
	return append(append(look, folderLines(h, f)...), modeLines(h.Modes, f)...), waits
}

// healthMessage numbers what is not fine: integrations not OK, root folder
// problems, media kinds that are not active; one line when all is good.
// Rate limits being waited out are listed after, apart from the count, and
// the link to the web UI's health page ends a message that lists anything.
func healthMessage(look []problem, waits [][]abi.ChatSpan, link string, f marks.Family) (abi.ChatMessage, []numbered) {
	fine := marks.Of(f, marks.HealthFine)
	switch {
	case len(look) == 0 && len(waits) == 0:
		return say(fine + " All good"), nil
	case len(look) == 0:
		return abi.ChatMessage{Lines: append([][]abi.ChatSpan{line(bold(fine + " Nothing needs a look"))}, waits...)}, nil
	}
	head := fmt.Sprintf("%d things need a look", len(look))
	if len(look) == 1 {
		head = "1 thing needs a look"
	}
	lines := [][]abi.ChatSpan{line(bold(head))}
	var fixes []numbered
	for i, p := range look {
		l := slices.Clone(p.line)
		l[0].Text = fmt.Sprintf("%d. %s", i+1, l[0].Text)
		lines = append(lines, l)
		if p.fixes {
			fixes = append(fixes, numbered{n: i + 1, ref: p.ref})
		}
	}
	lines = append(lines, waits...)
	if link != "" {
		lines = append(lines, line(healthLink(link)))
	}
	return abi.ChatMessage{Lines: lines}, fixes
}

// healthLink opens the web UI's health page; an address that is not https
// is shown as itself, which chat apps link on their own.
func healthLink(url string) abi.ChatSpan {
	text := "Open System › Health"
	if !strings.HasPrefix(url, "https://") {
		text = url
	}
	return abi.ChatSpan{Text: text, Style: abi.StyleLink, URL: url}
}

// integrationLines are the integrations that need a look and, apart, the
// rate-limited ones whose wait is being honoured. Root folders are listed
// by folderLines.
func integrationLines(list []integration, now time.Time, f marks.Family) (look []problem, waits [][]abi.ChatSpan) {
	for _, i := range list {
		name := i.Ref.Type + " " + i.Ref.Key
		rec := domain.IntegrationHealth{Status: domain.HealthStatus(i.Status), NextRetryAt: i.NextRetryAt}
		switch {
		case i.Ref.Type == rootFolderType:
		case health.Waiting(rec, now):
			waits = append(waits, line(plain(marks.Of(f, marks.OutcomeWaiting)+" "), bold(name), plain(": "+waitText(i.NextRetryAt, now))))
		case health.NeedsAttention(rec, now):
			l := line(plain(marks.Of(f, healthMark(i.Status))+" "), bold(name), plain(": "+i.Status))
			if i.Message != "" {
				l = append(l, plain(" · "+i.Message))
			}
			why := cmp.Or(i.Message, i.Status)
			look = append(look, problem{ref: fixRef{Type: i.Ref.Type, Key: i.Ref.Key, Why: why}, line: l, fixes: fixable(i)})
		}
	}
	return look, waits
}

// waitText is "waiting until 14:05 (rate limit)", naming the day when it
// is not today, or without a time when the service named none.
func waitText(until *time.Time, now time.Time) string {
	if until == nil {
		return "waiting (rate limit)"
	}
	return "waiting until " + untilText(until.Local(), now.Local()) + " (rate limit)"
}

// untilText is a local time when a wait ends: "14:05" today,
// "tomorrow 14:05", "2 Dec 14:05", or "1 Jan 2027 14:05" in another year.
func untilText(t, now time.Time) string {
	tomorrow := now.AddDate(0, 0, 1)
	switch {
	case sameDay(t, now):
		return t.Format("15:04")
	case sameDay(t, tomorrow):
		return "tomorrow " + t.Format("15:04")
	case t.Year() == now.Year():
		return t.Format("2 Jan 15:04")
	}
	return t.Format("2 Jan 2006 15:04")
}

func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}

// folderLines are the root folders with a problem; each can be checked again.
func folderLines(h healthView, f marks.Family) []problem {
	var out []problem
	for _, r := range h.RootFolders {
		if !r.Accessible || r.Problem != "" {
			why := cmp.Or(r.Problem, "not accessible")
			out = append(out, problem{ref: fixRef{Type: rootFolderType, Key: r.Path, Why: why}, fixes: true,
				line: line(plain(marks.Of(f, marks.HealthFailing)+" "), bold(r.Path), plain(": "+why))})
		}
	}
	return out
}

// modeLines name the media kinds in a mode other than active or disabled.
func modeLines(modes map[string]string, f marks.Family) []problem {
	var out []problem
	for _, k := range slices.Sorted(maps.Keys(modes)) {
		if mode := modes[k]; mode != "active" && mode != "disabled" {
			out = append(out, problem{line: line(plain(fmt.Sprintf("%s %s runs in %s mode", marks.Of(f, marks.NoteInfo), kindNames[k], mode)))})
		}
	}
	return out
}

// healthMark is the mark key of an integration's status: a warning when
// it works but is degraded, else failing.
func healthMark(status string) string {
	if status == "degraded" {
		return marks.HealthWarning
	}
	return marks.HealthFailing
}
