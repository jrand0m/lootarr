// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"context"
	"encoding/base32"
	"encoding/json"
	"io"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// Action kinds a button can carry: a closed set.
const (
	actPage    = "page"    // show another page of search results
	actPick    = "pick"    // a search result was chosen
	actProfile = "profile" // a quality profile was chosen for a pick
	actRefresh = "refresh" // redo /status in place
	actRemove  = "remove"  // a library item was chosen for removal
	actConfirm = "confirm" // remove it (one-shot, expires fast)
	actCancel  = "cancel"  // do nothing (one-shot)

	actPrioList    = "prioList"    // the priorities and a page of downloads
	actPrioCard    = "prioCard"    // one download's card
	actPrioritise  = "prioritise"  // prioritise a download
	actPrioStop    = "prioStop"    // stop a priority
	actPrioLevel   = "prioLevel"   // answer the question with a lower quality
	actPrioWait    = "prioWait"    // answer the question: keep waiting
	actPrioOthers  = "prioOthers"  // a page of the other releases (and a search)
	actPrioGrab    = "prioGrab"    // grab a release of the list
	actPrioConfirm = "prioConfirm" // grab a release set aside (one-shot, expires fast)
)

// action is what a button does, stored behind its token, never sent to
// the chat platform.
type action struct {
	Kind        string      `json:"k"`
	Query       string      `json:"q,omitempty"`
	MediaKind   string      `json:"mk,omitempty"`
	Page        int         `json:"p,omitempty"`
	Results     []candidate `json:"r,omitempty"`
	Notes       []string    `json:"n,omitempty"`
	Pick        *candidate  `json:"c,omitempty"`
	Profile     string      `json:"pr,omitempty"` // quality profile key
	ProfileName string      `json:"pn,omitempty"` // and its name, for the reply
	Item        *libItem    `json:"i,omitempty"`
	DeleteFiles bool        `json:"df,omitempty"`
	Download    int64       `json:"d,omitempty"`  // a download's id
	Priority    int64       `json:"pi,omitempty"` // a priority's id
	Level       string      `json:"lv,omitempty"` // a quality level
	Release     string      `json:"rl,omitempty"` // a release id
	Search      string      `json:"s,omitempty"`  // again | wider
	Title       string      `json:"t,omitempty"`  // the download's title, for the reply
}

// Button lifetimes: browsing buttons live a while, a confirmation briefly.
const (
	browseTTL  = 30 * time.Minute
	confirmTTL = 2 * time.Minute
	tokenBytes = 10 // 16 base32 characters
	dataPrefix = "t:"
)

var tokenEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// newToken draws an opaque button token.
func newToken(r io.Reader) (string, error) {
	b := make([]byte, tokenBytes)
	if _, err := io.ReadFull(r, b); err != nil {
		return "", err
	}
	return tokenEncoding.EncodeToString(b), nil
}

// token stores a reusable button for u's chat and user and returns its data.
func (c *conv) token(ctx context.Context, u abi.ChatUpdate, a action, ttl time.Duration, group string) (string, error) {
	tok, err := newToken(randReader)
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(a)
	if err != nil {
		return "", err
	}
	t := store.ChatToken{Instance: c.inst, Token: tok, ChatID: u.ChatID, UserID: u.UserID, Action: raw,
		Once: group != "", Group: group, ExpiresAt: c.now().Add(ttl)}
	return dataPrefix + tok, c.repo.PutTokens(ctx, t)
}

// buttonText bounds a button label as plain text.
func buttonText(s string) string { return plain(s).Text }

// button handles a press: the token must exist, be fresh, belong to this
// chat and user, and the user must still be allowed. Every press is
// acknowledged; what it does edits the message it was on.
func (c *conv) button(ctx context.Context, u abi.ChatUpdate) (outcome, error) {
	ack := &abi.ChatAnswerRequest{ButtonID: u.ButtonID}
	if ok, warn := c.allow(u.UserID); !ok {
		ack.Text = map[bool]string{true: "Slow down a little: too many presses."}[warn]
		return outcome{ack: ack}, nil
	}
	a, why, err := c.take(ctx, u)
	if err != nil || why != "" {
		ack.Text = why
		return outcome{ack: ack}, err
	}
	out, err := c.act(ctx, u, a)
	out.ack = ack
	return out, err
}

// take reads the pressed button's action; why explains a refusal.
func (c *conv) take(ctx context.Context, u abi.ChatUpdate) (action, string, error) {
	var a action
	tok, ok := strings.CutPrefix(u.Data, dataPrefix)
	if !ok {
		return a, "This button is not from lootarr.", nil
	}
	if allowed, err := c.allowed(ctx, u.UserID); err != nil || !allowed {
		return a, "This bot is private.", err
	}
	t, status, err := c.repo.UseToken(ctx, c.inst, tok, u.ChatID, u.UserID, c.now())
	if err != nil {
		return a, "", err
	}
	if why := refusals[status]; why != "" {
		return a, why, nil
	}
	if err := json.Unmarshal(t.Action, &a); err != nil {
		return a, "This button is broken; send the command again.", nil
	}
	return a, "", nil
}

var refusals = map[store.TokenStatus]string{
	store.TokenUnknown: "This button is not available; send the command again.",
	store.TokenExpired: "This button has expired; send the command again.",
	store.TokenUsed:    "Already done.",
}

// act runs a button's action.
func (c *conv) act(ctx context.Context, u abi.ChatUpdate, a action) (outcome, error) {
	var m abi.ChatMessage
	var err error
	switch a.Kind {
	case actPage:
		m, err = c.resultsView(ctx, u, a)
	case actPick:
		m, err = c.picked(ctx, u, a)
	case actProfile:
		m, err = c.add(ctx, a.Pick, profileChoice{Key: a.Profile, Name: a.ProfileName})
	case actRefresh:
		m, err = c.statusView(ctx, u)
	case actRemove:
		m, err = c.confirmView(ctx, u, a)
	case actConfirm:
		m, err = c.removeItem(ctx, a)
	case actCancel:
		m = say("Cancelled. Nothing was removed.")
	default:
		m, err = c.otherAct(ctx, u, a)
	}
	return outcome{replies: []reply{{chat: u.ChatID, msg: m, editID: u.MessageID}}}, err
}

// otherAct runs a priority button, or says the button is gone.
func (c *conv) otherAct(ctx context.Context, u abi.ChatUpdate, a action) (abi.ChatMessage, error) {
	m, ok, err := c.prioAct(ctx, u, a)
	if !ok {
		return say("This button is not available; send the command again."), err
	}
	return m, err
}
