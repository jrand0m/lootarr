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
	actPage       = "page"       // show a page of search results
	actItem       = "item"       // open a result: a movie, a series, an artist
	actSeason     = "season"     // open a season of a series
	actEpisodes   = "episodes"   // the episode picker of a season
	actAlbum      = "album"      // open an album of an artist
	actGet        = "get"        // download what was chosen
	actProfile    = "profile"    // a quality profile was chosen for a download
	actRefresh    = "refresh"    // redo /status in place
	actRemove     = "remove"     // a library item was chosen for removal
	actConfirm    = "confirm"    // remove it (one-shot, expires fast)
	actCancel     = "cancel"     // do nothing (one-shot)
	actPick       = "pick"       // a page of downloads to pick for a command
	actDlPause    = "dlPause"    // pause a download
	actDlResume   = "dlResume"   // resume a download
	actCard       = "card"       // one download's card
	actDlRemove   = "dlRemove"   // ask to remove a download from its client
	actDlRemoveDo = "dlRemoveDo" // remove it (one-shot, expires fast)

	actPrioList    = "prioList"    // the priorities and a page of downloads
	actPrioCard    = "prioCard"    // the card, as buttons sent before it was one card
	actPrioritise  = "prioritise"  // prioritise a download
	actPrioStop    = "prioStop"    // stop a priority
	actPrioLevel   = "prioLevel"   // answer the question with a lower quality
	actPrioWait    = "prioWait"    // answer the question: keep waiting
	actPrioOthers  = "prioOthers"  // a page of the other releases (and a search)
	actPrioGrab    = "prioGrab"    // grab a release of the list
	actPrioConfirm = "prioConfirm" // grab a release set aside (one-shot, expires fast)

	actMagnet       = "magnet"       // send a download's magnet as a message of its own
	actOffer        = "offer"        // answer a re-download offer
	actCleanup      = "cleanup"      // the cleanup's summary of a client
	actCleanupGroup = "cleanupGroup" // a page of a cleanup group's members
	actCleanupAsk   = "cleanupAsk"   // ask to remove a cleanup group
	actCleanupDo    = "cleanupDo"    // remove it (one-shot, expires fast)

	actFix = "fix" // check a health problem again (safe to repeat)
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
	Purpose     string      `json:"pp,omitempty"` // what a picker picks for: pause | resume | info
	From        *action     `json:"fr,omitempty"` // the view a card's Back returns to
	InCard      bool        `json:"ic,omitempty"` // pressed on a card: answer with the card again

	// Browsing: the result's page of seasons or albums, the season or
	// album open, the episode picker's episodes, choices and page, what a
	// download asks for, and the picture of the message the button is on.
	Sub    int          `json:"sp,omitempty"`
	Season int          `json:"sn,omitempty"`
	Album  *albumRef    `json:"al,omitempty"`
	Eps    []episodeRef `json:"eps,omitempty"`
	Chosen []int        `json:"ch,omitempty"`
	EpPage int          `json:"epp,omitempty"`
	Get    *download    `json:"g,omitempty"`
	Shown  string       `json:"ph,omitempty"`

	// Torrents: the cleanup's client, group and the count the owner saw;
	// a re-download offer and its answer.
	Client string `json:"cl,omitempty"`
	Group  string `json:"gr,omitempty"`
	Expect int    `json:"ex,omitempty"`
	Offer  int64  `json:"of,omitempty"`
	Accept bool   `json:"ac,omitempty"`

	// Health: the problem a fix button checks again.
	Fix *fixRef `json:"fx,omitempty"`
}

// parents say where Back goes from each browse view.
var parents = map[string]string{actItem: actPage, actSeason: actItem, actAlbum: actItem, actEpisodes: actSeason,
	actGet: actItem, actProfile: actItem}

// back is the view one level up: the list keeps its page, a result its
// page of seasons or albums, a season its picks.
func (a action) back() action {
	b := a
	b.Kind = parents[a.Kind]
	if b.Kind == actPage {
		b.Pick = nil
	}
	if b.Kind == actItem {
		b.Album, b.Eps, b.Chosen, b.EpPage = nil, nil, nil, 0
	}
	b.Get, b.Profile, b.ProfileName = nil, "", ""
	return b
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
// chat and user, and the user must still be allowed. A refused press is
// answered with why; what an accepted one does edits the message it was on.
func (c *conv) button(ctx context.Context, u abi.ChatUpdate) (outcome, work, error) {
	ack := &abi.ChatAnswerRequest{ButtonID: u.ButtonID}
	if u.Data == busyData {
		return outcome{ack: ack}, nil, nil // pressed while its message is busy: nothing to do
	}
	if ok, warn := c.allow(u.UserID); !ok {
		ack.Text = map[bool]string{true: "Slow down a little: too many presses."}[warn]
		return outcome{ack: ack}, nil, nil
	}
	a, why, err := c.take(ctx, u)
	if err != nil || why != "" {
		ack.Text = why
		return outcome{ack: ack}, nil, err
	}
	return outcome{}, func(ctx context.Context) (outcome, error) { return c.act(ctx, u, a) }, nil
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

// goneButton answers a button that is gone or of no known action.
const goneButton = "This button is not available; send the command again."

var refusals = map[store.TokenStatus]string{
	store.TokenUnknown: goneButton,
	store.TokenExpired: "This button has expired; send the command again.",
	store.TokenUsed:    "Already done.",
}

func deref(d *download) download {
	if d == nil {
		return download{What: getAll}
	}
	return *d
}

// viewFunc renders what a button's action shows.
type viewFunc func(context.Context, abi.ChatUpdate, action) (abi.ChatMessage, error)

// actions map each action kind onto what it shows.
func (c *conv) actions() map[string]viewFunc {
	return map[string]viewFunc{
		actPage: c.resultsView, actItem: c.itemView, actSeason: c.seasonView, actEpisodes: c.episodesView,
		actAlbum: c.albumView, actGet: c.get, actRemove: c.confirmView,
		actProfile: func(ctx context.Context, _ abi.ChatUpdate, a action) (abi.ChatMessage, error) {
			return c.add(ctx, a.Pick, deref(a.Get), profileChoice{Key: a.Profile, Name: a.ProfileName})
		},
		actRefresh: func(ctx context.Context, u abi.ChatUpdate, _ action) (abi.ChatMessage, error) {
			return c.statusView(ctx, u)
		},
		actConfirm: func(ctx context.Context, _ abi.ChatUpdate, a action) (abi.ChatMessage, error) {
			return c.removeItem(ctx, a)
		},
		actCancel: func(context.Context, abi.ChatUpdate, action) (abi.ChatMessage, error) {
			return say("Cancelled. Nothing was removed."), nil
		},
		actPick: c.pickView, actDlPause: c.dlPress(purposes["pause"]), actDlResume: c.dlPress(purposes["resume"]),
		actCard: c.cardView, actPrioCard: c.cardView, actDlRemove: c.removeConfirm,
		actDlRemoveDo: func(ctx context.Context, _ abi.ChatUpdate, a action) (abi.ChatMessage, error) {
			return c.removeDownload(ctx, a)
		},
		actPrioritise: c.prioritise,
		actMagnet:     c.magnetView, actOffer: c.answerOffer, actCleanup: c.cleanupView, actCleanupGroup: c.cleanupGroupView,
		actCleanupAsk: c.cleanupAsk, actCleanupDo: c.cleanupDo, actFix: c.fix,
	}
}

// act runs a button's action; it edits the message the button was on.
func (c *conv) act(ctx context.Context, u abi.ChatUpdate, a action) (outcome, error) {
	run, ok := c.actions()[a.Kind]
	if !ok {
		run = c.otherAct
	}
	m, err := run(ctx, u, a)
	r := reply{chat: u.ChatID, msg: m, editID: u.MessageID}
	if a.Kind == actMagnet { // the magnet is a message of its own; the card stays
		r.editID = 0
	}
	return outcome{replies: []reply{r}}, err
}

// otherAct runs a priority button, or says the button is gone.
func (c *conv) otherAct(ctx context.Context, u abi.ChatUpdate, a action) (abi.ChatMessage, error) {
	m, ok, err := c.prioAct(ctx, u, a)
	if !ok {
		return say(goneButton), err
	}
	return m, err
}
