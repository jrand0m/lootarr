// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jrand0m/lootarr/internal/chat/marks"
	"github.com/jrand0m/lootarr/internal/handle"
	"github.com/jrand0m/lootarr/internal/plaintext"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// target is what a command names: a download's handle, text to look for,
// both (a word shaped like a handle is tried as one first) or nothing.
type target struct {
	Handle    string
	Text      string
	Malformed bool // written as a handle (#…) but not one: unknown, never text
}

// readTarget reads a command's argument (pure).
func readTarget(arg string) target {
	s := strings.TrimSpace(arg)
	if s == "" {
		return target{}
	}
	h, ok := handle.Parse(s)
	explicit := strings.HasPrefix(s, "#")
	switch {
	case ok && explicit:
		return target{Handle: h}
	case ok:
		return target{Handle: h, Text: s}
	case explicit:
		return target{Handle: strings.ToLower(strings.TrimPrefix(s, "#")), Malformed: true}
	}
	return target{Text: s}
}

// pickPageSize is how many downloads a picker page lists.
const pickPageSize = 5

// pickLimit bounds the torrents a picker reads at once.
const pickLimit = 200

// purpose is what a picker and its command do to a download.
type purpose struct {
	key   string             // pause | resume | info
	verb  string             // pause | resume | open
	head  string             // the picker's question
	act   string             // the action a pick runs
	tool  string             // the write tool ("" for none)
	reach func(torrent) bool // the downloads it can act on, of lootarr's
	done  string             // the mark key of the confirmation
	word  string             // the confirmation
}

var purposes = map[string]purpose{
	"pause": {key: "pause", verb: "pause", head: "Pause which download?", act: actDlPause, tool: "pause_download", done: marks.StatusPaused, word: "Paused",
		reach: func(t torrent) bool { return !t.Paused && !finishedLine(t) }},
	"resume": {key: "resume", verb: "resume", head: "Resume which download?", act: actDlResume, tool: "resume_download", done: marks.OutcomeDone,
		word: "Resumed", reach: func(t torrent) bool { return t.Paused }},
	"info": {key: "info", verb: "open", head: "Which download?", act: actCard, reach: func(torrent) bool { return true }},
}

// finishedLine reports a download whose line is finished or failed.
func finishedLine(t torrent) bool {
	return slices.Contains([]string{marks.StatusCompleted, marks.StatusSeeding, marks.StatusFailed, marks.StatusRemoved}, lineOf(t).Status)
}

// reaches reports whether the purpose can act on t: lootarr's downloads
// only.
func (p purpose) reaches(t torrent) bool { return t.DownloadID != 0 && p.reach(t) }

// downloadHandler is the command of a purpose (/pause, /resume).
func (c *conv) downloadHandler(verb string) func(context.Context, abi.ChatUpdate, string) (outcome, error) {
	return func(ctx context.Context, u abi.ChatUpdate, arg string) (outcome, error) {
		m, err := c.downloadCommand(ctx, u, purposes[verb], arg)
		return answer(u.ChatID, m), err
	}
}

// downloadCommand acts on the download a handle names; text or nothing
// lists the downloads to pick from.
func (c *conv) downloadCommand(ctx context.Context, u abi.ChatUpdate, p purpose, arg string) (abi.ChatMessage, error) {
	t := readTarget(arg)
	found, err := c.byHandle(ctx, t)
	switch {
	case err != nil:
		return c.unreadable(err), nil
	case found != nil:
		return c.actions()[p.act](ctx, u, action{Kind: p.act, Download: found.DownloadID})
	case t.handleOnly():
		return c.unknownHandle(t.Handle), nil
	}
	all, err := c.torrents(ctx, t.Text)
	if err != nil {
		return c.unreadable(err), nil
	}
	return c.textAnswer(ctx, u, p, t, all)
}

// textAnswer is the picker of what text names, or why there is none.
func (c *conv) textAnswer(ctx context.Context, u abi.ChatUpdate, p purpose, t target, all []torrent) (abi.ChatMessage, error) {
	switch {
	case t.Text == "" || slices.ContainsFunc(all, func(x torrent) bool { return x.DownloadID != 0 }):
		return c.pickPage(ctx, u, action{Kind: actPick, Purpose: p.key, Query: t.Text}, all)
	case len(all) > 0:
		return refusedSay(c.family, "lootarr can "+p.verb+" only the downloads it grabbed."), nil
	case t.Handle != "":
		return c.unknownHandle(t.Handle), nil
	}
	return warnSay(c.family, "No download matches “"+t.Text+"”. Send /status to see the handles."), nil
}

// handleOnly reports whether the target names a handle and nothing else
// (pure): without that download the answer is that the handle is unknown.
func (t target) handleOnly() bool { return t.Malformed || t.Handle != "" && t.Text == "" }

// byHandle looks up the download of the target's handle; nil when there
// is no well-formed handle or no download has it.
func (c *conv) byHandle(ctx context.Context, t target) (*torrent, error) {
	if t.Malformed || t.Handle == "" {
		return nil, nil
	}
	var st torrentStatus
	err := c.call(ctx, "list_client_torrents", map[string]any{"handle": t.Handle}, &st)
	if len(st.Items) == 0 {
		return nil, err
	}
	return &st.Items[0], err
}

// torrents are the torrents text names ("" all), up to pickLimit.
func (c *conv) torrents(ctx context.Context, text string) ([]torrent, error) {
	args := map[string]any{"limit": pickLimit}
	if text != "" {
		args["query"] = text
	}
	var st torrentStatus
	err := c.call(ctx, "list_client_torrents", args, &st)
	return st.Items, err
}

func (c *conv) unreadable(err error) abi.ChatMessage {
	return warnSay(c.family, "Cannot read the download clients right now: "+toolError(err))
}

func (c *conv) unknownHandle(h string) abi.ChatMessage {
	return message(line(plain(marks.Of(c.family, marks.NoteWarning)+" I don't know the handle "), code(h),
		plain(". Send /status to see the handles.")))
}

// pickView is a picker page read afresh (a page button); a button of no
// known purpose is gone.
func (c *conv) pickView(ctx context.Context, u abi.ChatUpdate, a action) (abi.ChatMessage, error) {
	if _, ok := purposes[a.Purpose]; !ok {
		return say(goneButton), nil
	}
	all, err := c.torrents(ctx, a.Query)
	if err != nil {
		return c.unreadable(err), nil
	}
	return c.pickPage(ctx, u, a, all)
}

// pickPage lists a page of the downloads the purpose reaches, one button
// each, with previous and next.
func (c *conv) pickPage(ctx context.Context, u abi.ChatUpdate, a action, all []torrent) (abi.ChatMessage, error) {
	p := purposes[a.Purpose]
	list := slices.DeleteFunc(slices.Clone(all), func(t torrent) bool { return !p.reaches(t) })
	if len(list) == 0 {
		return say("Nothing to " + p.verb + "."), nil
	}
	pages := pageCount(len(list), pickPageSize)
	a.Page = min(a.Page, pages-1)
	v := c.view(ctx, u, "", action{})
	v.text(bold(p.head))
	at := a
	for _, t := range list[a.Page*pickPageSize : min((a.Page+1)*pickPageSize, len(list))] {
		l := lineOf(t)
		v.text(renderLine(l, c.family)...)
		v.row(v.button(pickLabel(l, c.family), action{Kind: p.act, Download: t.DownloadID, From: &at}))
	}
	v.pager(a, a.Page, pages, func(to *action, n int) { to.Page = n })
	return v.done()
}

// pickLabelMax bounds a picker button's label, in characters.
const pickLabelMax = 40

// pickLabel is a picker button: the status mark, the name cut to fit, the
// handle (pure).
func pickLabel(l dlLine, f marks.Family) string {
	head, tail := marks.Of(f, l.Status)+" ", " "+marks.Of(f, marks.Separator)+" "+l.Handle
	room := pickLabelMax - utf8.RuneCountInString(head+tail) - 1 // and the cut mark
	return head + plaintext.Clean(l.Name, room, false) + tail
}

// dlPress pauses or resumes a's download: on a card the answer is the
// card again, elsewhere the confirmation.
func (c *conv) dlPress(p purpose) viewFunc {
	return func(ctx context.Context, u abi.ChatUpdate, a action) (abi.ChatMessage, error) {
		if !a.InCard {
			return c.dlAct(ctx, p, a.Download)
		}
		if err := c.dlWrite(ctx, p, a.Download); err != nil {
			return refusedSay(c.family, toolError(err)), nil
		}
		return c.cardView(ctx, u, a)
	}
}

func (c *conv) dlWrite(ctx context.Context, p purpose, id int64) error {
	var ignored any
	return c.call(ctx, p.tool, map[string]any{"id": id}, &ignored)
}

// dlAct pauses or resumes a download and answers with its line read again.
func (c *conv) dlAct(ctx context.Context, p purpose, id int64) (abi.ChatMessage, error) {
	if err := c.dlWrite(ctx, p, id); err != nil {
		return refusedSay(c.family, toolError(err)), nil
	}
	m := say(marks.Of(c.family, p.done) + " " + p.word)
	var st torrentStatus // the line read again is a courtesy: without it the answer stands
	_ = c.call(ctx, "list_client_torrents", map[string]any{"downloadIds": []int64{id}}, &st)
	if len(st.Items) > 0 {
		m.Lines = append(m.Lines, renderLine(lineOf(st.Items[0]), c.family))
	}
	return m, nil
}
