// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"cmp"
	"context"
	"fmt"
	"time"

	"github.com/jrand0m/lootarr/internal/chat/marks"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// Re-download offers: a library file went missing and its release can be
// fetched again from the stored magnet once the owner agrees. Every
// allowed user gets the question; one answer closes it.

// offerTTL is how long an offer's buttons work.
const offerTTL = 7 * 24 * time.Hour

// offer is a re-download offer as its message names it.
type offer struct {
	ID      int64
	Release string
	Kind    string
	Item    string // the item's name
}

// offerOf reads an offer from its event; an item the event does not name
// is named from the release.
func offerOf(ev domain.Event, d domain.RedownloadOfferData) offer {
	return offer{ID: d.Offer, Release: d.Name, Kind: string(d.Item.Kind),
		Item: cmp.Or(domain.ItemsTitle(ev.Items), nameOf(d.Name, d.Item.Kind))}
}

// offerNotify asks every allowed user whether to download the release
// again; offers are always sent, whatever groups the instance notifies.
func (r *runner) offerNotify(ctx context.Context, ev domain.Event) error {
	var d domain.RedownloadOfferData
	if decode(ev.Data, &d) != nil {
		return nil
	}
	users, err := r.conv.recipients(ctx)
	if err != nil {
		return err
	}
	o, now := offerOf(ev, d), r.clk.now()
	entries := make([]store.ChatOutbox, 0, len(users))
	for _, u := range users { // a private chat's id is its user's id
		m, err := r.conv.offerMessage(ctx, abi.ChatUpdate{ChatID: u, UserID: u}, o)
		if err != nil {
			return err
		}
		entries = append(entries, store.ChatOutbox{Instance: r.conv.inst, ChatID: u, Coalesce: fmt.Sprintf("offer:%d", o.ID),
			Message: m, NextAt: now, ExpiresAt: now.Add(notifyTTL), CreatedAt: now})
	}
	if len(entries) == 0 {
		return nil
	}
	if err := r.repo.Enqueue(ctx, entries...); err != nil {
		return err
	}
	r.wake.Poke()
	return nil
}

// offerMessage asks whether to download the release again, with
// Re-download and Dismiss that one press uses up.
func (c *conv) offerMessage(ctx context.Context, u abi.ChatUpdate, o offer) (abi.ChatMessage, error) {
	m := message(line(plain(kindPrefix(o.Kind, c.family)), bold(o.Item), plain(": its file is missing. Re-download "), plain(o.Release),
		plain(" from the stored magnet?")))
	group := fmt.Sprintf("offer:%d", o.ID)
	dismiss := action{Kind: actOffer, Offer: o.ID, Title: o.Release, MediaKind: o.Kind}
	accept := dismiss
	accept.Accept = true
	yes, err := c.token(ctx, u, accept, offerTTL, group)
	if err != nil {
		return m, err
	}
	no, err := c.token(ctx, u, dismiss, offerTTL, group)
	m.Buttons = [][]abi.ChatButton{{{Label: "Re-download", Data: yes}, {Label: "Dismiss", Data: no}}}
	return m, err
}

// answerOffer accepts or dismisses an offer; an accepted one names the new
// download by its handle when it can be read.
func (c *conv) answerOffer(ctx context.Context, _ abi.ChatUpdate, a action) (abi.ChatMessage, error) {
	var out struct {
		DownloadID int64 `json:"downloadId"`
	}
	answer := map[bool]string{true: "accept", false: "dismiss"}[a.Accept]
	if err := c.call(ctx, "answer_redownload_offer", map[string]any{"offerId": a.Offer, "answer": answer}, &out); err != nil {
		return refusedSay(c.family, toolError(err)), nil
	}
	if !a.Accept {
		return say("Dismissed: lootarr does not download it again."), nil
	}
	spans := line(plain(marks.Of(c.family, marks.OutcomeDone)+" Re-downloading "), bold(nameOf(a.Title, domain.MediaKind(a.MediaKind))))
	if h := c.handleOf(ctx, out.DownloadID); h != "" {
		spans = append(spans, plain(" "+marks.Of(c.family, marks.Separator)+" "), code(h))
	}
	return message(spans), nil
}

// handleOf is a download's handle; "" when there is none or it cannot be
// read.
func (c *conv) handleOf(ctx context.Context, id int64) string {
	var d stored
	if id == 0 || c.call(ctx, "get_download", map[string]any{"id": id}, &d) != nil {
		return ""
	}
	return d.Handle
}
