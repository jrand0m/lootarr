// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"cmp"
	"context"
	"fmt"

	"github.com/jrand0m/lootarr/internal/chat/marks"
	"github.com/jrand0m/lootarr/internal/plaintext"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// The card's part of the torrent archive: where a removed download went,
// its magnet and the re-download offer while one is open.

// torrentRef is a download's torrent record as get_download names it.
type torrentRef struct {
	ID              int64    `json:"id"`
	MagnetAvailable bool     `json:"magnetAvailable"`
	Private         bool     `json:"private"`
	Removal         *removal `json:"removal"`
}

// removal is how a torrent left its client.
type removal struct {
	Reason       string `json:"reason"`
	FilesRemoved int    `json:"filesRemoved"`
	FilesKept    int    `json:"filesKept"`
}

// removalLines say where a download that left its client went: the
// client, why, and the files kept in the library and deleted.
func (k card) removalLines(f marks.Family) [][]abi.ChatSpan {
	if k.d.Torrent == nil || k.d.Torrent.Removal == nil {
		return nil
	}
	r := k.d.Torrent.Removal
	text := joinFacts("Removed from "+cmp.Or(k.d.Downloader, "its client"), r.Reason, files(r.FilesKept)+" kept (library)",
		fmt.Sprintf("%d deleted", r.FilesRemoved))
	return [][]abi.ChatSpan{line(plain(marks.Of(f, marks.StatusRemoved) + " " + text))}
}

// files reads "1 file", "3 files".
func files(n int) string {
	if n == 1 {
		return "1 file"
	}
	return fmt.Sprintf("%d files", n)
}

// offerItem is an open re-download offer as list_redownload_offers names
// it.
type offerItem struct {
	ID        int64  `json:"id"`
	TorrentID int64  `json:"torrentId"`
	Name      string `json:"name"`
}

// offerList is list_redownload_offers.
type offerList struct {
	Offers []offerItem `json:"offers"`
}

// openOffer is the open offer of a removed download's torrent; only a
// removed download can have one, so no other card asks.
func (c *conv) openOffer(ctx context.Context, t *torrentRef) *offerItem {
	if t == nil || t.Removal == nil {
		return nil
	}
	var l offerList
	if c.call(ctx, "list_redownload_offers", map[string]any{"state": "open"}, &l) != nil {
		return nil
	}
	for _, o := range l.Offers {
		if o.TorrentID == t.ID {
			return &o
		}
	}
	return nil
}

// archiveButtons are Magnet when the archive has the magnet and
// Re-download while an offer is open, on one row.
func (c *conv) archiveButtons(v *view, k card, at action) {
	var magnet, again abi.ChatButton
	if t := k.d.Torrent; t != nil && t.MagnetAvailable {
		magnet = v.button(marks.Of(c.family, marks.ActionMagnet)+" Magnet", with(at, actMagnet))
	}
	if o := k.offer; o != nil {
		again = v.button("Re-download", action{Kind: actOffer, Offer: o.ID, Accept: true, Title: o.Name, MediaKind: k.d.Kind})
	}
	v.row(magnet, again)
}

// magnetView answers Magnet with the download's magnet.
func (c *conv) magnetView(ctx context.Context, _ abi.ChatUpdate, a action) (abi.ChatMessage, error) {
	var t struct {
		Magnet  string `json:"magnet"`
		Private bool   `json:"private"`
	}
	if err := c.call(ctx, "get_torrent", map[string]any{"downloadId": a.Download}, &t); err != nil {
		return warnSay(c.family, "Cannot read the magnet right now: "+toolError(err)), nil
	}
	return magnetMessage(t.Magnet, t.Private, c.family), nil
}

// magnetMessage is the magnet as one code span to copy (pure); a private
// torrent's magnet stays in the web UI.
func magnetMessage(magnet string, private bool, f marks.Family) abi.ChatMessage {
	switch {
	case private:
		return say("Private torrent: copy its magnet in the web UI.")
	case magnet == "":
		return warnSay(f, "No magnet is stored for this download.")
	case utf16Len(magnet) > platform.Text:
		return warnSay(f, "This magnet is too long for a message: copy it in the web UI.")
	}
	return message(line(abi.ChatSpan{Text: plaintext.Clean(magnet, platform.Text, false), Style: abi.StyleCode}))
}
