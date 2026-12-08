// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"fmt"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/rescue"
	"github.com/jrand0m/lootarr/internal/rescuer"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// The words of the priority rescue's messages (pure).

// stepTexts say where a prioritised download's rescue stands.
var stepTexts = map[string]string{
	string(rescue.StepPinned):      "Priority",
	string(rescue.StepMoreSeeders): "Priority · more seeders",
	string(rescue.StepAsked):       "Priority · waiting for your answer",
	string(rescue.StepListed):      "Priority · pick a release",
}

// notEligible explain why a download cannot be prioritised.
var notEligible = map[string]string{
	rescue.NotTorrent:    "Only torrents can be prioritised.",
	rescue.NotKind:       "Books cannot be prioritised.",
	rescue.NotHeld:       "This download is on hold.",
	rescue.NotUnfinished: "This download is finished.",
	rescue.NotActive:     "lootarr does not manage this kind right now.",
}

// endTexts say why a priority ended.
var endTexts = map[string]string{
	rescuer.WhyImported: "Done: %s imported.",
	rescuer.WhyStopped:  "Stopped prioritising %s.",
}

func endText(title, why string) string {
	if f, ok := endTexts[why]; ok {
		return fmt.Sprintf(f, title)
	}
	return fmt.Sprintf("%s: priority ended (%s).", title, why)
}

// percent is a progress fraction as a whole percentage.
func percent(p float64) string { return fmt.Sprintf("%d%%", int(p*100+0.5)) }

// size is a byte count in decimal units.
func size(b int64) string { return strings.TrimSuffix(rate(b), "/s") }

// seedersText is the connected seeders and the last scrape with its age.
func seedersText(s rescuer.Seeders, now time.Time) string {
	out := fmt.Sprintf("%d seeders", s.Connected)
	if s.Scraped != nil && s.ScrapedAt != nil {
		out += fmt.Sprintf(" · %d on the trackers %s ago", *s.Scraped, eta(int64(now.Sub(*s.ScrapedAt).Seconds())))
	}
	return out
}

// listLine is one priority or download of the list.
func listLine(v rescuer.View) []abi.ChatSpan {
	facts := []string{percent(v.Progress), fmt.Sprintf("%d seeders", v.Seeders.Connected)}
	if t, ok := stepTexts[v.Step]; ok {
		facts = append([]string{t}, facts...)
	}
	return line(plain(kindMarks[string(v.Kind)]), bold(v.Title), plain(" · "+strings.Join(facts, " · ")))
}

// listHead opens the list: the priorities and their limit.
func listHead(l rescuer.Listing) abi.ChatMessage {
	m := message(line(bold(fmt.Sprintf("⭐ Prioritised (%d of %d)", len(l.Priorities), l.Max))))
	if len(l.Priorities) == 0 {
		m.Lines = append(m.Lines, line(plain("Nothing yet. Open a download below to prioritise it.")))
	}
	for _, v := range l.Priorities {
		m.Lines = append(m.Lines, listLine(v))
	}
	head := "Downloads"
	if l.Query != "" {
		head += " matching “" + l.Query + "”"
	}
	m.Lines = append(m.Lines, line(bold(head)))
	if len(l.Downloads) == 0 {
		m.Lines = append(m.Lines, line(plain("No unfinished torrents.")))
	}
	for _, v := range l.Downloads {
		m.Lines = append(m.Lines, listLine(v))
	}
	return m
}

// cardLines are one download's facts.
func cardLines(v rescuer.View, el *rescuer.Eligibility, now time.Time) abi.ChatMessage {
	m := message(line(plain(kindMarks[string(v.Kind)]), bold(v.Title)))
	facts := []string{percent(v.Progress)}
	if v.Speed > 0 {
		facts = append(facts, rate(v.Speed))
	}
	m.Lines = append(m.Lines, line(plain(strings.Join(facts, " · "))), line(plain(seedersText(v.Seeders, now))))
	switch {
	case v.NoQueue:
		m.Lines = append(m.Lines, line(plain("The client has no queue: it runs it as it can.")))
	case v.QueuePosition > 0:
		m.Lines = append(m.Lines, line(plain(fmt.Sprintf("Position %d in the client's queue", v.QueuePosition))))
	}
	if t, ok := stepTexts[v.Step]; ok {
		m.Lines = append(m.Lines, line(bold("⭐ "+t)))
	}
	if el != nil && !el.OK {
		m.Lines = append(m.Lines, line(plain(notEligibleText(el.Reason))))
	}
	return m
}

func notEligibleText(reason string) string {
	if t, ok := notEligible[reason]; ok {
		return t
	}
	return "This download cannot be prioritised (" + reason + ")."
}

// releaseLine is one release of the list.
func releaseLine(n int, l rescue.Line) [][]abi.ChatSpan {
	facts := fmt.Sprintf("%s · %s · %d seeders · %s · %s", l.Quality, size(l.Size), l.Seeders, l.Indexer, eta(int64(l.AgeDays)*86400))
	verdict := "Accepted"
	if !l.Accepted {
		verdict = l.Reason
		if l.MoreReasons > 0 {
			verdict += fmt.Sprintf(" (+%d more reasons)", l.MoreReasons)
		}
	}
	return [][]abi.ChatSpan{line(bold(fmt.Sprintf("%d. ", n)), plain(l.Title)), line(plain(facts)), line(plain(verdict))}
}

// releasesHead opens a page of the other releases.
func releasesHead(title string, p rescuer.ReleasePage) abi.ChatMessage {
	head := fmt.Sprintf("Other releases for %s (%d)", title, p.Total)
	if p.Pages > 1 {
		head += fmt.Sprintf(" · page %d of %d", p.Page, p.Pages)
	}
	m := message(line(bold(head)))
	if p.Total == 0 {
		m.Lines = append(m.Lines, line(plain("None found. Search again, or wait.")))
	}
	for i, l := range p.Lines {
		m.Lines = append(m.Lines, releaseLine((p.Page-1)*rescue.PageSize+i+1, l)...)
	}
	return m
}

// retryText says when a search may run again.
func retryText(at string, now time.Time) string {
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return "Searched recently; try again later."
	}
	return "Searched recently; try again in " + eta(max(int64(t.Sub(now).Seconds()), 60)) + "."
}
