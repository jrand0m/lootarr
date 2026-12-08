// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"context"
	"fmt"

	"github.com/jrand0m/lootarr/internal/chat/marks"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// libItem is one search_library match.
type libItem struct {
	Kind  string `json:"kind"`
	ID    int64  `json:"id"`
	Title string `json:"title"`
	Year  int    `json:"year,omitempty"`
}

func (i libItem) name() string {
	if i.Year > 0 {
		return fmt.Sprintf("%s (%d)", i.Title, i.Year)
	}
	return i.Title
}

// removeLimit is how many library matches /remove offers.
const removeLimit = 10

// remove runs /remove: library matches as buttons; a pick asks to confirm.
func (c *conv) remove(ctx context.Context, u abi.ChatUpdate, q string) (outcome, error) {
	if q == "" {
		return answer(u.ChatID, say("What should I remove? For example: /remove dune")), nil
	}
	var page struct {
		Items []libItem `json:"items"`
	}
	if err := c.call(ctx, "search_library", map[string]any{"query": q, "limit": removeLimit}, &page); err != nil {
		return answer(u.ChatID, warnSay(c.family, "Cannot search the library right now: "+toolError(err))), nil
	}
	if len(page.Items) == 0 {
		return answer(u.ChatID, say(fmt.Sprintf("Nothing in the library matches “%s”.", q))), nil
	}
	m := message(line(bold("Which one should be removed?")))
	for _, it := range page.Items {
		item := it
		tok, err := c.token(ctx, u, action{Kind: actRemove, Item: &item}, browseTTL, "")
		if err != nil {
			return outcome{}, err
		}
		m.Buttons = append(m.Buttons, []abi.ChatButton{{Label: buttonText(kindPrefix(it.Kind, c.family) + it.name()), Data: tok}})
	}
	return answer(u.ChatID, m), nil
}

// confirmView asks to confirm a removal with buttons that work once,
// together, for two minutes.
func (c *conv) confirmView(ctx context.Context, u abi.ChatUpdate, a action) (abi.ChatMessage, error) {
	if a.Item == nil {
		return c.broken(), nil
	}
	m := message(line(plain("Remove "), bold(a.Item.name()), plain(" from lootarr?")),
		line(plain("It stops being wanted and its queued downloads are removed. These buttons work for two minutes.")))
	group, err := newToken(randReader)
	if err != nil {
		return m, err
	}
	for _, b := range []struct {
		label string
		a     action
	}{
		{"Remove, keep files", action{Kind: actConfirm, Item: a.Item}},
		{marks.Of(c.family, marks.ActionRemove) + " Remove and delete files", action{Kind: actConfirm, Item: a.Item, DeleteFiles: true}},
		{"Cancel", action{Kind: actCancel}},
	} {
		tok, err := c.token(ctx, u, b.a, confirmTTL, group)
		if err != nil {
			return m, err
		}
		m.Buttons = append(m.Buttons, []abi.ChatButton{{Label: b.label, Data: tok}})
	}
	return m, nil
}

// removeItem removes a confirmed item through lootarr's cancel-request
// action; files are deleted only when chosen.
func (c *conv) removeItem(ctx context.Context, a action) (abi.ChatMessage, error) {
	if a.Item == nil {
		return c.broken(), nil
	}
	var out struct {
		RemovedDownloads int `json:"removedDownloads"`
	}
	args := map[string]any{"kind": a.Item.Kind, "id": a.Item.ID, "deleteFiles": a.DeleteFiles}
	if err := c.call(ctx, "cancel_request", args, &out); err != nil {
		return refusedSay(c.family, "Could not remove "+a.Item.name()+": "+toolError(err)+" Nothing was changed."), nil
	}
	files := "files kept"
	if a.DeleteFiles {
		files = "files deleted"
	}
	return message(line(bold(marks.Of(c.family, marks.ActionRemove)+" Removed "+a.Item.name())),
		line(plain(fmt.Sprintf("No longer wanted; %d queued downloads removed; %s.", out.RemovedDownloads, files)))), nil
}
