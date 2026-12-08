// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"fmt"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/chat/marks"
	"github.com/jrand0m/lootarr/internal/display"
	"github.com/jrand0m/lootarr/internal/domain"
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

// endTexts say why a priority ended; the done one carries its mark.
var endTexts = map[string]struct{ mark, text string }{
	rescuer.WhyImported: {marks.OutcomeDone, "Done: %s imported."},
	rescuer.WhyStopped:  {"", "Stopped prioritising %s."},
}

func endText(name, why string, f marks.Family) string {
	e, ok := endTexts[why]
	switch {
	case !ok:
		return fmt.Sprintf("%s: priority ended (%s).", name, why)
	case e.mark != "":
		return marks.Of(f, e.mark) + " " + fmt.Sprintf(e.text, name)
	}
	return fmt.Sprintf(e.text, name)
}

// size is a byte count in decimal units.
func size(b int64) string { return strings.TrimSuffix(rate(b), "/s") }

// nameOf is a release in the one name format.
func nameOf(release string, kind domain.MediaKind) string {
	return display.FromRelease(release, kind).String()
}

// viewTorrent is a priority's or download's line source when the clients
// do not list it.
func viewTorrent(v rescuer.View) torrent {
	return torrent{Name: v.Title, Kind: string(v.Kind), Progress: v.Progress, Speed: v.Speed, DownloadID: v.DownloadID}
}

// prioLine is a priority's or download's line, then its rescue step.
func prioLine(v rescuer.View, byID map[int64]torrent, f marks.Family) []abi.ChatSpan {
	t, ok := byID[v.DownloadID]
	if !ok {
		t = viewTorrent(v)
	}
	l := renderLine(lineOf(t), f)
	if s, ok := stepTexts[v.Step]; ok {
		l = append(l, plain(" "+marks.Of(f, marks.Separator)+" "+s))
	}
	return l
}

// listHead opens the list: the priorities and their limit, then a page of
// downloads, each as its line.
func listHead(l rescuer.Listing, byID map[int64]torrent, f marks.Family) abi.ChatMessage {
	m := message(line(bold(fmt.Sprintf("%s Prioritised (%d of %d)", marks.Of(f, marks.ActionPriority), len(l.Priorities), l.Max))))
	if len(l.Priorities) == 0 {
		m.Lines = append(m.Lines, line(plain("Nothing yet. Open a download below to prioritise it.")))
	}
	for _, v := range l.Priorities {
		m.Lines = append(m.Lines, prioLine(v, byID, f))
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
		m.Lines = append(m.Lines, prioLine(v, byID, f))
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
	facts := fmt.Sprintf("%s · %s · %d seeders · %s · %s", l.Quality, size(l.Size), l.Seeders, l.Indexer, ageText(l.AgeDays))
	verdict := "Accepted"
	if !l.Accepted {
		verdict = l.Reason
		if l.MoreReasons > 0 {
			verdict += fmt.Sprintf(" (+%d more reasons)", l.MoreReasons)
		}
	}
	return [][]abi.ChatSpan{line(bold(fmt.Sprintf("%d. ", n)), plain(l.Title)), line(plain(facts)), line(plain(verdict))}
}

// ageText is a release's age in days: "today" for less than one.
func ageText(days int) string {
	if days <= 0 {
		return "today"
	}
	return eta(int64(days) * 86400)
}

// releasesHead opens a page of the other releases, naming the download in
// the one name format.
func releasesHead(title string, p rescuer.ReleasePage) abi.ChatMessage {
	head := fmt.Sprintf("Other releases for %s (%d)", nameOf(title, ""), p.Total)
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
