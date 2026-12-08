// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/chat/marks"
	"github.com/jrand0m/lootarr/internal/rescue"
	"github.com/jrand0m/lootarr/internal/rescuer"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// The priority rescue in the chat: /priority lists the prioritised
// downloads and lootarr's unfinished torrents; a download's card
// prioritises or stops it; the rescue's questions and release lists come as
// messages with buttons.

// askTTL is how long a rescue question's buttons stay valid.
const askTTL = 24 * time.Hour

// Answers of the rescue tools.
type (
	prioritized struct {
		Priority rescuer.View `json:"priority"`
	}
	stopped struct {
		Ended bool `json:"ended"`
	}
)

// priorityCommand runs /priority [text]: the list, filtered by text.
func (c *conv) priorityCommand(ctx context.Context, u abi.ChatUpdate, q string) (outcome, error) {
	m, err := c.priorityOf(ctx, u, readTarget(q))
	return answer(u.ChatID, m), err
}

// priorityOf prioritises the download a handle names at once; text lists
// the matching downloads, nothing all of them.
func (c *conv) priorityOf(ctx context.Context, u abi.ChatUpdate, t target) (abi.ChatMessage, error) {
	found, err := c.byHandle(ctx, t)
	switch {
	case err != nil:
		return c.unreadable(err), nil
	case found != nil:
		return c.prioritise(ctx, u, action{Download: found.DownloadID})
	case t.handleOnly():
		return c.unknownHandle(t.Handle), nil
	}
	return c.prioListView(ctx, u, action{Kind: actPrioList, Query: t.Text})
}

// prioListView is the list page: the priorities, then a page of downloads
// (pages count from zero in buttons, from one in the tools).
func (c *conv) prioListView(ctx context.Context, u abi.ChatUpdate, a action) (abi.ChatMessage, error) {
	var l rescuer.Listing
	if err := c.call(ctx, "list_priorities", map[string]any{"downloads": true, "query": a.Query, "page": a.Page + 1}, &l); err != nil {
		return warnSay(c.family, "Cannot read the downloads right now: "+toolError(err)), nil
	}
	all := slices.Concat(l.Priorities, l.Downloads)
	byID := c.linesOf(ctx, all)
	m := listHead(l, byID, c.family)
	for _, v := range all {
		tok, err := c.token(ctx, u, action{Kind: actCard, Download: v.DownloadID, From: &a}, browseTTL, "")
		if err != nil {
			return m, err
		}
		t, ok := byID[v.DownloadID]
		if !ok {
			t = viewTorrent(v)
		}
		m.Buttons = append(m.Buttons, []abi.ChatButton{{Label: buttonText("Open " + lineOf(t).Name), Data: tok}})
	}
	pages := (l.Total + rescue.PageSize - 1) / rescue.PageSize
	nav, err := c.navigation(ctx, u, action{Kind: actPrioList, Query: a.Query}, a.Page, pages)
	if len(nav) > 0 {
		m.Buttons = append(m.Buttons, nav)
	}
	return m, err
}

// linesOf reads the clients' lines of the views' downloads by id; without
// them the lines are made from the views.
func (c *conv) linesOf(ctx context.Context, views []rescuer.View) map[int64]torrent {
	out := map[int64]torrent{}
	if len(views) == 0 {
		return out
	}
	ids := make([]int64, 0, len(views))
	for _, v := range views {
		ids = append(ids, v.DownloadID)
	}
	var st torrentStatus
	_ = c.call(ctx, "list_client_torrents", map[string]any{"downloadIds": ids}, &st)
	for _, t := range st.Items {
		out[t.DownloadID] = t
	}
	return out
}

// labeled is a button to be: its label and its action.
type labeled struct {
	label string
	a     action
}

// buttons stores one button per row.
func (c *conv) buttons(ctx context.Context, u abi.ChatUpdate, ttl time.Duration, group string, bs []labeled) ([][]abi.ChatButton, error) {
	var rows [][]abi.ChatButton
	for _, b := range bs {
		tok, err := c.token(ctx, u, b.a, ttl, group)
		if err != nil {
			return rows, err
		}
		rows = append(rows, []abi.ChatButton{{Label: buttonText(b.label), Data: tok}})
	}
	return rows, nil
}

// prioButtons are a prioritised download's actions: the question's levels
// when it asks, the other releases and stop.
func (c *conv) prioButtons(ctx context.Context, u abi.ChatUpdate, v rescuer.View, group string) ([][]abi.ChatButton, error) {
	var bs []labeled
	ttl := browseTTL
	if v.Step == string(rescue.StepAsked) && !v.Waiting {
		ttl = askTTL
		for _, r := range v.Levels {
			bs = append(bs, labeled{fmt.Sprintf("%s · %d seeders", r.Level, r.Seeders), action{Kind: actPrioLevel, Priority: v.ID, Level: r.Level}})
		}
		bs = append(bs, labeled{"Keep waiting", action{Kind: actPrioWait, Priority: v.ID}})
	}
	bs = append(bs, labeled{"Other releases", action{Kind: actPrioOthers, Priority: v.ID, Title: v.Title}},
		labeled{marks.Of(c.family, marks.ActionPriority) + " Stop priority", action{Kind: actPrioStop, Priority: v.ID}})
	return c.buttons(ctx, u, ttl, group, bs)
}

// prioritise prioritises a's download for the chat that asked, then
// shows its card; the priority's messages follow it there.
func (c *conv) prioritise(ctx context.Context, u abi.ChatUpdate, a action) (abi.ChatMessage, error) {
	var out prioritized
	if err := c.call(ctx, "prioritize_download", map[string]any{"id": a.Download}, &out); err != nil {
		return c.refusal(ctx, u, err)
	}
	if err := c.follow(ctx, u, out.Priority.ID); err != nil {
		return abi.ChatMessage{}, err
	}
	return c.cardView(ctx, u, a)
}

func (c *conv) follow(ctx context.Context, u abi.ChatUpdate, priority int64) error {
	return c.repo.Follow(ctx, store.ChatFollow{Priority: priority, Instance: c.inst, ChatID: u.ChatID, UserID: u.UserID, CreatedAt: c.now()})
}

func (c *conv) prioStop(ctx context.Context, u abi.ChatUpdate, priority int64) (abi.ChatMessage, error) {
	var out stopped
	if err := c.call(ctx, "stop_priority", map[string]any{"id": priority}, &out); err != nil {
		return c.refusal(ctx, u, err)
	}
	if !out.Ended {
		return say("This download is not prioritised any more."), nil
	}
	return say(marks.Of(c.family, marks.OutcomeDone) + " Stopped. The download keeps going in the usual queue order."), nil
}

// prioAnswer answers the rescue's question: a level or keep waiting.
func (c *conv) prioAnswer(ctx context.Context, u abi.ChatUpdate, a action, answer string) (abi.ChatMessage, error) {
	var out rescuer.Answered
	err := c.call(ctx, "answer_priority", map[string]any{"id": a.Priority, "answer": answer, "level": a.Level}, &out)
	if err != nil {
		return c.refusal(ctx, u, err, a.Priority)
	}
	if out.Switched != nil {
		return switchedText(out.Switched), nil
	}
	return say(marks.Of(c.family, marks.OutcomeWaiting) + " OK, lootarr keeps waiting. Open it with /priority to pick a release."), nil
}

func switchedText(sw *rescuer.Switch) abi.ChatMessage {
	m := message(line(plain("Switched to "), bold(nameOf(sw.To.Title, "")), plain(fmt.Sprintf(" (%s, %d seeders).", sw.To.Level, sw.To.Seeders))))
	if sw.Downgrade != nil {
		m.Lines = append(m.Lines, line(plain("Took "+sw.To.Level+" as you chose.")))
	}
	m.Lines = append(m.Lines, line(plain("The old one waits at the bottom; the first one imported stays.")))
	return m
}

// prioReleases shows a page of the other releases; a question still open
// is answered "others" first.
func (c *conv) prioReleases(ctx context.Context, u abi.ChatUpdate, a action) (abi.ChatMessage, error) {
	if a.Search == "" && a.Page == 0 {
		var ignored rescuer.Answered // a priority with no question stays as it is
		_ = c.call(ctx, "answer_priority", map[string]any{"id": a.Priority, "answer": rescuer.AnswerOthers}, &ignored)
	}
	return c.listReleases(ctx, u, a)
}

// listReleases shows a page of the other releases.
func (c *conv) listReleases(ctx context.Context, u abi.ChatUpdate, a action) (abi.ChatMessage, error) {
	var p rescuer.ReleasePage
	args := map[string]any{"id": a.Priority, "page": a.Page + 1}
	if a.Search != "" {
		args["search"] = a.Search
	}
	if err := c.call(ctx, "list_priority_releases", args, &p); err != nil {
		return c.refusal(ctx, u, err, a.Priority)
	}
	return c.releasesView(ctx, u, a.Priority, a.Title, p)
}

// releasesView renders a page with a grab button per grabbable line,
// paging, the searches and stop.
func (c *conv) releasesView(ctx context.Context, u abi.ChatUpdate, priority int64, title string, p rescuer.ReleasePage) (abi.ChatMessage, error) {
	m := releasesHead(title, p)
	var bs []labeled
	for i, l := range p.Lines {
		if l.Grab != rescue.GrabNever {
			n := (p.Page-1)*rescue.PageSize + i + 1
			bs = append(bs, labeled{fmt.Sprintf("Grab %d", n), action{Kind: actPrioGrab, Priority: priority, Release: l.ReleaseID, Title: title}})
		}
	}
	if p.Wider {
		bs = append(bs, labeled{"Wider releases", action{Kind: actPrioOthers, Priority: priority, Search: rescuer.SearchWider, Title: title}})
	}
	bs = append(bs, labeled{"Search again", action{Kind: actPrioOthers, Priority: priority, Search: rescuer.SearchAgain, Title: title}},
		labeled{marks.Of(c.family, marks.ActionPriority) + " Stop priority", action{Kind: actPrioStop, Priority: priority}})
	rows, err := c.buttons(ctx, u, browseTTL, "", bs)
	if err != nil {
		return m, err
	}
	nav, err := c.navigation(ctx, u, action{Kind: actPrioOthers, Priority: priority, Title: title}, p.Page-1, p.Pages)
	m.Buttons = rows
	if len(nav) > 0 {
		m.Buttons = append(m.Buttons, nav)
	}
	return m, err
}

// prioGrab grabs a release of the list; one set aside asks first.
func (c *conv) prioGrab(ctx context.Context, u abi.ChatUpdate, a action, confirm bool) (abi.ChatMessage, error) {
	var out rescuer.Picked
	err := c.call(ctx, "grab_priority_release", map[string]any{"id": a.Priority, "releaseId": a.Release, "confirm": confirm}, &out)
	if code, msg := codeOf(err); code == "needs_confirm" {
		return c.confirmGrab(ctx, u, a, msg)
	}
	if err != nil {
		return c.refusal(ctx, u, err, a.Priority)
	}
	if out.Added != nil {
		if err := c.follow(ctx, u, out.Added.ID); err != nil {
			return abi.ChatMessage{}, err
		}
		return message(line(plain(marks.Of(c.family, marks.ActionPriority)+" Grabbed and prioritised "), bold(nameOf(out.Added.Title, out.Added.Kind)),
			plain(" beside the old one."))), nil
	}
	if out.Switched != nil {
		return switchedText(out.Switched), nil
	}
	return say("Grabbed."), nil
}

// confirmGrab asks before grabbing a release set aside (2 minutes).
func (c *conv) confirmGrab(ctx context.Context, u abi.ChatUpdate, a action, reason string) (abi.ChatMessage, error) {
	m := message(line(plain("Grab this release anyway? "), bold(reason)))
	group := fmt.Sprintf("prio-grab:%d:%s", a.Priority, a.Release)
	ok, err := c.token(ctx, u, action{Kind: actPrioConfirm, Priority: a.Priority, Release: a.Release, Title: a.Title}, confirmTTL, group)
	if err != nil {
		return m, err
	}
	no, err := c.token(ctx, u, action{Kind: actCancel}, confirmTTL, group)
	m.Buttons = [][]abi.ChatButton{{{Label: "Grab", Data: ok}, {Label: "Cancel", Data: no}}}
	return m, err
}

// priorityCodes are the refusals the rescue tools name.
var priorityCodes = []string{"not_found", "not_eligible", "limit", "no_question", "level_gone", "budget", "needs_confirm",
	"refused", "unknown_release"}

// codeOf splits a rescue tool's refusal into its code and message.
func codeOf(err error) (string, string) {
	if err == nil {
		return "", ""
	}
	code, msg, ok := strings.Cut(err.Error(), ": ")
	if ok && slices.Contains(priorityCodes, code) {
		return code, msg
	}
	return "", err.Error()
}

// refusal says why a rescue tool refused, in the chat's words.
func (c *conv) refusal(ctx context.Context, u abi.ChatUpdate, err error, priority ...int64) (abi.ChatMessage, error) {
	code, msg := codeOf(err)
	f := c.family
	switch code {
	case "not_eligible":
		return refusedSay(f, notEligibleText(msg)), nil
	case "limit":
		return c.limitView(ctx, u, msg)
	case "budget":
		return say(marks.Of(f, marks.OutcomeWaiting) + " " + retryText(msg, c.now())), nil
	case "refused":
		return refusedSay(f, "This release can never be grabbed: "+msg+"."), nil
	case "no_question":
		return say("This question was answered already."), nil
	case "unknown_release":
		return warnSay(f, "This release is not in the list any more; search again."), nil
	case "level_gone":
		return c.levelGone(ctx, u, priority)
	case "not_found":
		return warnSay(f, "This download is gone."), nil
	}
	return warnSay(f, "Cannot do that right now: "+toolError(err)), nil
}

// levelGone lists the other releases when the chosen level has none left.
func (c *conv) levelGone(ctx context.Context, u abi.ChatUpdate, priority []int64) (abi.ChatMessage, error) {
	if len(priority) == 0 {
		return say("No release is left at that quality."), nil
	}
	m, err := c.listReleases(ctx, u, action{Priority: priority[0]}) // listed already: no answer
	m.Lines = append([][]abi.ChatSpan{line(plain("No release is left at that quality; here are the others."))}, m.Lines...)
	return m, err
}

// limitView names the priorities to stop before another one.
func (c *conv) limitView(ctx context.Context, u abi.ChatUpdate, most string) (abi.ChatMessage, error) {
	m := refusedSay(c.family, most+" downloads are prioritised already, the most allowed. Stop one first:")
	var l rescuer.Listing
	if err := c.call(ctx, "list_priorities", map[string]any{}, &l); err != nil {
		return m, nil
	}
	var bs []labeled
	for _, v := range l.Priorities {
		bs = append(bs, labeled{marks.Of(c.family, marks.ActionPriority) + " Stop " + nameOf(v.Title, v.Kind), action{Kind: actPrioStop, Priority: v.ID}})
	}
	var err error
	m.Buttons, err = c.buttons(ctx, u, browseTTL, "", bs)
	return m, err
}

// prioActions are the priority buttons' handlers.
func (c *conv) prioActions() map[string]func(context.Context, abi.ChatUpdate, action) (abi.ChatMessage, error) {
	return map[string]func(context.Context, abi.ChatUpdate, action) (abi.ChatMessage, error){
		actPrioList: c.prioListView,
		actPrioStop: func(ctx context.Context, u abi.ChatUpdate, a action) (abi.ChatMessage, error) {
			return c.prioStop(ctx, u, a.Priority)
		},
		actPrioLevel: func(ctx context.Context, u abi.ChatUpdate, a action) (abi.ChatMessage, error) {
			return c.prioAnswer(ctx, u, a, rescuer.AnswerLevel)
		},
		actPrioWait: func(ctx context.Context, u abi.ChatUpdate, a action) (abi.ChatMessage, error) {
			return c.prioAnswer(ctx, u, a, rescuer.AnswerWait)
		},
		actPrioOthers: c.prioReleases,
		actPrioGrab: func(ctx context.Context, u abi.ChatUpdate, a action) (abi.ChatMessage, error) {
			return c.prioGrab(ctx, u, a, false)
		},
		actPrioConfirm: func(ctx context.Context, u abi.ChatUpdate, a action) (abi.ChatMessage, error) {
			return c.prioGrab(ctx, u, a, true)
		},
	}
}

// prioAct runs a priority button; ok is false for any other button.
func (c *conv) prioAct(ctx context.Context, u abi.ChatUpdate, a action) (m abi.ChatMessage, ok bool, err error) {
	run, ok := c.prioActions()[a.Kind]
	if ok {
		m, err = run(ctx, u, a)
	}
	return m, ok, err
}
