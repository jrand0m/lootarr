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
	"time"

	"github.com/jrand0m/lootarr/internal/chat/marks"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/health"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

func (c *conv) health(ctx context.Context, u abi.ChatUpdate, _ string) (outcome, error) {
	var h healthView
	if err := c.call(ctx, "get_health", map[string]any{}, &h); err != nil {
		return answer(u.ChatID, warnSay(c.family, "Cannot read lootarr's health right now: "+toolError(err))), nil
	}
	return answer(u.ChatID, healthMessage(h, c.now(), c.family)), nil
}

// healthMessage lists what is not fine: integrations not OK, root folder
// problems, media kinds that are not active; one line when all is good.
// Rate limits being waited out are listed after, apart from the count.
func healthMessage(h healthView, now time.Time, f marks.Family) abi.ChatMessage {
	look, waits := integrationLines(h.Integrations, now, f)
	lines := append(append(look, folderLines(h, f)...), modeLines(h.Modes, f)...)
	fine := marks.Of(f, marks.HealthFine)
	switch {
	case len(lines) == 0 && len(waits) == 0:
		return say(fine + " All good")
	case len(lines) == 0:
		return abi.ChatMessage{Lines: append([][]abi.ChatSpan{line(bold(fine + " Nothing needs a look"))}, waits...)}
	}
	head := fmt.Sprintf("%d things need a look", len(lines))
	if len(lines) == 1 {
		head = "1 thing needs a look"
	}
	return abi.ChatMessage{Lines: append(append([][]abi.ChatSpan{line(bold(head))}, lines...), waits...)}
}

// integrationLines are the integrations that need a look and, apart, the
// rate-limited ones whose wait is being honoured.
func integrationLines(list []integration, now time.Time, f marks.Family) (look, waits [][]abi.ChatSpan) {
	for _, i := range list {
		name := bold(i.Ref.Type + " " + i.Ref.Key)
		rec := domain.IntegrationHealth{Status: domain.HealthStatus(i.Status), NextRetryAt: i.NextRetryAt}
		switch {
		case health.Waiting(rec, now):
			waits = append(waits, line(plain(marks.Of(f, marks.OutcomeWaiting)+" "), name, plain(": "+waitText(i.NextRetryAt, now))))
		case health.NeedsAttention(rec, now):
			l := line(plain(marks.Of(f, healthMark(i.Status))+" "), name, plain(": "+i.Status))
			if i.Message != "" {
				l = append(l, plain(" · "+i.Message))
			}
			look = append(look, l)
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

func folderLines(h healthView, f marks.Family) [][]abi.ChatSpan {
	var lines [][]abi.ChatSpan
	for _, r := range h.RootFolders {
		if !r.Accessible || r.Problem != "" {
			lines = append(lines, line(plain(marks.Of(f, marks.HealthFailing)+" "), bold(r.Path), plain(": "+cmp.Or(r.Problem, "not accessible"))))
		}
	}
	return lines
}

// modeLines name the media kinds in a mode other than active or disabled.
func modeLines(modes map[string]string, f marks.Family) [][]abi.ChatSpan {
	var lines [][]abi.ChatSpan
	for _, k := range slices.Sorted(maps.Keys(modes)) {
		if mode := modes[k]; mode != "active" && mode != "disabled" {
			lines = append(lines, line(plain(fmt.Sprintf("%s %s runs in %s mode", marks.Of(f, marks.NoteInfo), kindNames[k], mode))))
		}
	}
	return lines
}

// healthMark is the mark key of an integration's status: a warning when
// it works but is degraded, else failing.
func healthMark(status string) string {
	if status == "degraded" {
		return marks.HealthWarning
	}
	return marks.HealthFailing
}
