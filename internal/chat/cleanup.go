// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/jrand0m/lootarr/internal/chat/marks"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// /cleanup clears a download client's backlog group by group: a summary of
// the groups, a group's members page by page, a confirmation that carries
// the count the owner saw, and what the removal did. When the group
// changed in between, nothing is removed and the new count is asked again.

// cleanupView is torrent_cleanup: a client's torrents in the groups.
type cleanupView struct {
	Client   string         `json:"client"`
	Checking int            `json:"checking"`
	Groups   []cleanupGroup `json:"groups"`
	Excluded struct {
		KeepSeeding int `json:"keepSeeding"`
		Held        int `json:"held"`
	} `json:"excluded"`
}

// cleanupGroup is one group with its totals; Members may list only the
// first ones, More counts the rest.
type cleanupGroup struct {
	Key       string          `json:"key"`
	Count     int             `json:"count"`
	Size      int64           `json:"size"`
	Removable int             `json:"removable"`
	Kept      int             `json:"kept"`
	More      int             `json:"more"`
	Members   []cleanupMember `json:"members"`
}

// cleanupMember is one torrent of a group.
type cleanupMember struct {
	Name      string `json:"name"`
	Size      int64  `json:"size"`
	Verdict   string `json:"verdict"`
	Removable bool   `json:"removable"`
	Why       string `json:"why"`
	Waiting   bool   `json:"waiting"`
}

// cleanupResult is confirm_torrent_cleanup: totals and the first results.
type cleanupResult struct {
	Results []cleanupOutcome `json:"results"`
	Removed int              `json:"removed"`
	Kept    int              `json:"kept"`
	Failed  int              `json:"failed"`
}

// cleanupOutcome is what the removal did to one torrent.
type cleanupOutcome struct {
	Name    string `json:"name"`
	Outcome string `json:"outcome"`
	Why     string `json:"why"`
}

// groupNames are the groups in plain words.
var groupNames = map[string]string{"imported-stopped": "Imported and stopped", "given-up": "Given up",
	"stuck-untracked": "Stuck, not grabbed", "finished-untracked": "Finished, not grabbed"}

func groupName(key string) string { return cmp.Or(groupNames[key], key) }

// unfinishedGroups are the groups whose torrents never finished: their files go,
// where the other groups delete only what the library holds a copy of.
var unfinishedGroups = map[string]bool{"given-up": true, "stuck-untracked": true}

func deletesText(key string) string {
	if unfinishedGroups[key] {
		return "unfinished files are deleted"
	}
	return "duplicates are deleted"
}

// keptReasons name why members stay, by their verdict, in the order shown.
var (
	keptReasons     = map[string]string{"only-copy": "only copy", "unknown": "files missing", "": "checking", "checking": "checking"}
	keptReasonOrder = []string{"only copy", "files missing", "checking", "kept"}
)

// line is the group's summary: name, count, size, how many can go and why
// the others stay (pure).
func (g cleanupGroup) line() string {
	if g.Count == 0 {
		return groupName(g.Key) + " · none"
	}
	parts := []string{groupName(g.Key), strconv.Itoa(g.Count), sizeText(g.Size), fmt.Sprintf("%d can go", g.Removable)}
	return joinFacts(append(parts, g.keptParts()...)...)
}

// keptParts count the members that stay by reason when the members listed
// cover them all, else as one count.
func (g cleanupGroup) keptParts() []string {
	if g.Kept == 0 {
		return nil
	}
	tally, n := map[string]int{}, 0
	for _, m := range g.Members {
		if !m.Removable {
			tally[cmp.Or(keptReasons[m.Verdict], "kept")]++
			n++
		}
	}
	if n != g.Kept {
		return []string{fmt.Sprintf("%d kept", g.Kept)}
	}
	var out []string
	for _, r := range keptReasonOrder {
		if tally[r] > 0 {
			out = append(out, fmt.Sprintf("%d %s", tally[r], r))
		}
	}
	return out
}

// group is the view's group of key; an empty one when the view has none.
func (v cleanupView) group(key string) cleanupGroup {
	for _, g := range v.Groups {
		if g.Key == key {
			return g
		}
	}
	return cleanupGroup{Key: key}
}

// empty reports a client with nothing in any group.
func (v cleanupView) empty() bool {
	for _, g := range v.Groups {
		if g.Count > 0 {
			return false
		}
	}
	return true
}

// summaryLines are the client, one line per group, the torrents left
// alone and the ones still being checked (pure).
func summaryLines(v cleanupView, f marks.Family) [][]abi.ChatSpan {
	lines := [][]abi.ChatSpan{line(bold("Cleanup · " + v.Client))}
	if v.empty() {
		lines = append(lines, line(plain("Nothing to clean up in "+v.Client+".")))
	} else {
		for _, g := range v.Groups {
			lines = append(lines, line(plain(g.line())))
		}
	}
	var alone []string
	if n := v.Excluded.KeepSeeding; n > 0 {
		alone = append(alone, fmt.Sprintf("%d kept seeding", n))
	}
	if n := v.Excluded.Held; n > 0 {
		alone = append(alone, fmt.Sprintf("%d on hold", n))
	}
	if len(alone) > 0 {
		lines = append(lines, line(plain("Left alone: "+joinFacts(alone...))))
	}
	if v.Checking > 0 {
		lines = append(lines, line(plain(fmt.Sprintf("%s %d being checked: send /cleanup again in a while.",
			marks.Of(f, marks.OutcomeWaiting), v.Checking))))
	}
	return lines
}

// readCleanup reads a client's groups ("" for the default client), each
// with its first members.
func (c *conv) readCleanup(ctx context.Context, client string) (cleanupView, error) {
	return c.cleanupCall(ctx, map[string]any{"client": client})
}

// readGroup reads page p (from 0) of a group's members; a page past the
// end, when the group shrank, reads its last page.
func (c *conv) readGroup(ctx context.Context, client, key string, p int) (cleanupGroup, int, error) {
	v, err := c.cleanupCall(ctx, map[string]any{"client": client, "group": key, "page": p + 1})
	g := v.group(key)
	if err == nil && len(g.Members) == 0 && g.Count > 0 {
		p = (g.Count - 1) / cleanupPage
		v, err = c.cleanupCall(ctx, map[string]any{"client": client, "group": key, "page": p + 1})
		g = v.group(key)
	}
	return g, p, err
}

// cleanupCall runs torrent_cleanup; an empty client is left out.
func (c *conv) cleanupCall(ctx context.Context, args map[string]any) (cleanupView, error) {
	if args["client"] == "" {
		delete(args, "client")
	}
	var v cleanupView
	return v, c.call(ctx, "torrent_cleanup", args, &v)
}

func (c *conv) cleanupUnreadable(err error) abi.ChatMessage {
	return warnSay(c.family, "Cannot read the cleanup right now: "+toolError(err))
}

func (c *conv) cleanupCommand(ctx context.Context, u abi.ChatUpdate, client string) (outcome, error) {
	m, err := c.cleanupView(ctx, u, action{Client: client})
	return answer(u.ChatID, m), err
}

// cleanupView is the summary with Remove per group that has torrents to
// remove and Details per group that has any.
func (c *conv) cleanupView(ctx context.Context, u abi.ChatUpdate, a action) (abi.ChatMessage, error) {
	v, err := c.readCleanup(ctx, a.Client)
	if err != nil {
		return c.cleanupUnreadable(err), nil
	}
	return c.summary(ctx, u, v)
}

func (c *conv) summary(ctx context.Context, u abi.ChatUpdate, cv cleanupView) (abi.ChatMessage, error) {
	v := c.view(ctx, u, "", action{})
	v.m.Lines = summaryLines(cv, c.family)
	for _, g := range cv.Groups {
		if g.Removable > 0 {
			v.row(v.button(c.removeLabel(groupName(g.Key)), action{Kind: actCleanupAsk, Client: cv.Client, Group: g.Key, Expect: g.Removable}))
		}
	}
	for _, g := range cv.Groups {
		if g.Count > 0 {
			v.row(v.button(marks.Of(c.family, marks.NoteInfo)+" Details: "+groupName(g.Key), action{Kind: actCleanupGroup, Client: cv.Client, Group: g.Key}))
		}
	}
	return v.done()
}

func (c *conv) removeLabel(what string) string {
	return marks.Of(c.family, marks.ActionRemove) + " Remove " + what
}

// cleanupPage is how many members a details page lists.
const cleanupPage = 10

// cleanupGroupView is a page of a group's members with why each stays,
// the pages, Remove when some can go and Back to the summary.
func (c *conv) cleanupGroupView(ctx context.Context, u abi.ChatUpdate, a action) (abi.ChatMessage, error) {
	g, p, err := c.readGroup(ctx, a.Client, a.Group, a.Page)
	switch {
	case err != nil:
		return c.cleanupUnreadable(err), nil
	case g.Count == 0:
		return warnSay(c.family, "This group is empty now; send /cleanup again."), nil
	}
	pages := p + 1 + (g.More+cleanupPage-1)/cleanupPage
	v := c.view(ctx, u, "", action{})
	v.text(plain(g.line()))
	for i, m := range g.Members {
		v.text(plain(strconv.Itoa(p*cleanupPage+i+1)+". "), plain(m.Name), plain(" · "+joinFacts(sizeText(m.Size), memberState(m))))
	}
	if pages > 1 {
		v.text(plain(fmt.Sprintf("Page %d of %d", p+1, pages)))
	}
	v.pager(a, p, pages, func(to *action, n int) { to.Page = n })
	if g.Removable > 0 {
		v.row(v.button(c.removeLabel(groupName(g.Key)), action{Kind: actCleanupAsk, Client: a.Client, Group: g.Key, Expect: g.Removable}))
	}
	v.row(v.button(marks.Of(c.family, marks.NavBack)+" Back", action{Kind: actCleanup, Client: a.Client}))
	return v.done()
}

// memberState says whether a member can go and why it stays.
func memberState(m cleanupMember) string {
	switch {
	case !m.Removable:
		return "kept: " + cmp.Or(m.Why, "checking files")
	case m.Waiting:
		return "can go (waited for a seeding slot past the limit)"
	}
	return "can go"
}

// cleanupAsk asks to confirm removing a group.
func (c *conv) cleanupAsk(ctx context.Context, u abi.ChatUpdate, a action) (abi.ChatMessage, error) {
	return c.confirmCleanup(ctx, u, a.Client, a.Group, a.Expect)
}

// confirmCleanup names the count, the group and the client, and what
// stays; its buttons work once, together, for two minutes.
func (c *conv) confirmCleanup(ctx context.Context, u abi.ChatUpdate, client, key string, n int) (abi.ChatMessage, error) {
	m := message(line(plain(fmt.Sprintf("Remove %s of '%s' from %s?", count(n, "torrent"), groupName(key), client))),
		line(plain("Library files stay; "+deletesText(key)+"; magnets are kept.")))
	group := fmt.Sprintf("cleanup:%s:%d", key, c.now().UnixNano())
	yes, err := c.token(ctx, u, action{Kind: actCleanupDo, Client: client, Group: key, Expect: n}, confirmTTL, group)
	if err != nil {
		return m, err
	}
	no, err := c.token(ctx, u, action{Kind: actCancel}, confirmTTL, group)
	m.Buttons = [][]abi.ChatButton{{{Label: buttonText(c.removeLabel(strconv.Itoa(n))), Data: yes}, {Label: "Cancel", Data: no}}}
	return m, err
}

// cleanupDo removes the group when it still holds the count confirmed.
func (c *conv) cleanupDo(ctx context.Context, u abi.ChatUpdate, a action) (abi.ChatMessage, error) {
	var r cleanupResult
	err := c.call(ctx, "confirm_torrent_cleanup", map[string]any{"client": a.Client, "group": a.Group, "expect": a.Expect}, &r)
	switch {
	case changedList(err):
		return c.cleanupChanged(ctx, u, a)
	case err != nil:
		return refusedSay(c.family, toolError(err)), nil
	}
	return c.cleanupResultView(ctx, u, a, r)
}

func isEmpty(s string) bool { return s == "" }

// changedList reports the refusal of a group whose count changed.
func changedList(err error) bool {
	return err != nil && (strings.Contains(err.Error(), "cleanup_changed") || strings.Contains(err.Error(), "group changed"))
}

// cleanupChanged answers with the new summary and, when some can still
// go, a fresh confirmation of the new count.
func (c *conv) cleanupChanged(ctx context.Context, u abi.ChatUpdate, a action) (abi.ChatMessage, error) {
	cv, err := c.readCleanup(ctx, a.Client)
	if err != nil {
		return c.cleanupUnreadable(err), nil
	}
	g := cv.group(a.Group)
	m, err := c.summary(ctx, u, cv)
	head := fmt.Sprintf("The list changed: none of '%s' can go now.", groupName(a.Group))
	if g.Removable > 0 && err == nil {
		var ask abi.ChatMessage
		ask, err = c.confirmCleanup(ctx, u, cv.Client, a.Group, g.Removable)
		head = fmt.Sprintf("The list changed: %d can go now.", g.Removable)
		m.Lines, m.Buttons = append(m.Lines, ask.Lines...), ask.Buttons
	}
	m.Lines = append([][]abi.ChatSpan{warnSay(c.family, head).Lines[0]}, m.Lines...)
	return m, err
}

// cleanupResultView is what the removal did: the totals, each torrent kept
// or failed with why, and Details of the group.
func (c *conv) cleanupResultView(ctx context.Context, u abi.ChatUpdate, a action, r cleanupResult) (abi.ChatMessage, error) {
	v := c.view(ctx, u, "", action{})
	v.text(plain(fmt.Sprintf("%s Removed %d · kept %d · failed %d", marks.Of(c.family, marks.OutcomeDone), r.Removed, r.Kept, r.Failed)))
	for _, o := range r.Results {
		if o.Outcome == "kept" || o.Outcome == "failed" {
			v.text(plain(o.Name), plain(": "+strings.Join(slices.DeleteFunc([]string{o.Outcome, o.Why}, isEmpty), ", ")))
		}
	}
	v.row(v.button(marks.Of(c.family, marks.NoteInfo)+" Details", action{Kind: actCleanupGroup, Client: a.Client, Group: a.Group}))
	return v.done()
}
