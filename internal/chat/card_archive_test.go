// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/chat/marks"
	"github.com/jrand0m/lootarr/internal/rescuer"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// duneMagnet is a public torrent's magnet as the archive keeps it.
const duneMagnet = "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567&dn=Family.Guy.S18E02.1080p.WEB.x264-TBS" +
	"&tr=udp%3A%2F%2Ftracker.example%3A1337%2Fannounce"

// storedRemoved is the episode after lootarr removed its torrent from the
// client: imported, its magnet kept.
func storedRemoved() stored {
	s := storedEpisode("removed")
	s.Progress = 1
	s.Torrent = &torrentRef{ID: 7, MagnetAvailable: true, Removal: &removal{Reason: "imported and stopped", FilesRemoved: 1, FilesKept: 3}}
	return s
}

// openOffers answer list_redownload_offers: one for the episode's torrent
// and one for another torrent.
func openOffers() map[string]any {
	return map[string]any{"offers": []map[string]any{
		{"id": 4, "torrentId": 8, "name": "Other.Release", "state": "open"},
		{"id": 5, "torrentId": 7, "name": "Family.Guy.S18E02.1080p.WEB.x264-TBS[TGx]", "state": "open"},
	}}
}

// archiveWorld is a card whose download the clients no longer list.
func archiveWorld(t *testing.T, f marks.Family, s stored, offers map[string]any) (*conv, *fakeTools) {
	t.Helper()
	c, tools := newDownloadConv(t, f)
	tools.results["get_download"], tools.results["list_priorities"] = s, rescuer.Listing{}
	tools.results["list_redownload_offers"] = offers
	tools.results["get_torrent"] = map[string]any{"id": 7, "magnet": duneMagnet, "private": false}
	tools.results["answer_redownload_offer"] = map[string]any{"state": "accepted", "downloadId": 12}
	return c, tools
}

// pressNew presses a button whose answer is a message of its own.
func pressNew(t *testing.T, c *conv, m abi.ChatMessage, label string) abi.ChatMessage {
	t.Helper()
	o, err := c.handle(t.Context(), press(t, m, label, 1))
	if err != nil || len(o.replies) != 1 || o.replies[0].editID != 0 {
		t.Fatalf("%s: %+v, %v", label, o.replies, err)
	}
	return o.replies[0].msg
}

func dataFits(t *testing.T, m abi.ChatMessage) {
	t.Helper()
	for _, row := range m.Buttons {
		for _, b := range row {
			if len(b.Data) > platform.DataBytes {
				t.Errorf("%q carries %d bytes", b.Label, len(b.Data))
			}
		}
	}
}

func TestTheCardOfARemovedDownloadSaysWhereItWentAndOffersItBack(t *testing.T) {
	c, tools := archiveWorld(t, marks.Emoji, storedRemoved(), openOffers())
	m := cardOf(t, c, &action{Kind: actRefresh})
	got := texts(m)
	if got[0] != "🧹 📺 🟩🟩🟩🟩🟩 k7m2 · Family Guy S18E02" {
		t.Errorf("a removed download reads as removed: %q", got[0])
	}
	if last := got[len(got)-1]; last != "🧹 Removed from qbittorrent · imported and stopped · 3 files kept (library) · 1 deleted" {
		t.Errorf("the removal line follows the facts: %q", last)
	}
	if l := strings.Join(labels(m), "|"); l != "🧲 Magnet|Re-download|‹ Back" {
		t.Fatalf("no pause and no remove for a download that left its client: %s", l)
	}
	if a := tools.args["list_redownload_offers"]; len(a) != 1 || fmt.Sprint(a[0]) != "map[state:open]" {
		t.Fatalf("%v", a)
	}
	dataFits(t, m)
	done := tap(t, c, m, "Re-download")
	if a := tools.args["answer_redownload_offer"]; len(a) != 1 || fmt.Sprint(a[0]) != "map[answer:accept offerId:5]" {
		t.Fatalf("the offer of this download's torrent is accepted: %v", a)
	}
	if got := strings.Join(texts(done), "\n"); got != "✅ Re-downloading Family Guy S18E02 · k7m2" {
		t.Fatal(got)
	}
}

func TestTheCardAsksForOffersOnlyForARemovedDownload(t *testing.T) {
	s := storedEpisode("imported")
	s.Torrent = &torrentRef{ID: 7, MagnetAvailable: true}
	c, tools := archiveWorld(t, marks.Text, s, openOffers())
	m := cardOf(t, c, nil)
	if l := strings.Join(labels(m), "|"); l != "∩ Magnet|⊖ Remove" {
		t.Fatalf("magnet while the torrent is in the client: %s", l)
	}
	lacks(t, m, "Removed from")
	if len(tools.args["list_redownload_offers"]) != 0 {
		t.Fatal("no offer can be open for a download still in its client")
	}
	s.Torrent.MagnetAvailable = false
	c, _ = archiveWorld(t, marks.Text, s, openOffers())
	if l := strings.Join(labels(cardOf(t, c, nil)), "|"); l != "⊖ Remove" {
		t.Fatalf("no magnet, no button: %s", l)
	}
	s.Torrent = nil
	c, _ = archiveWorld(t, marks.Text, s, openOffers())
	if l := strings.Join(labels(cardOf(t, c, nil)), "|"); l != "⊖ Remove" {
		t.Fatalf("no torrent record, no button: %s", l)
	}
}

func TestARemovedDownloadWithoutAnOpenOfferHasNoReDownload(t *testing.T) {
	s := storedRemoved()
	s.Torrent.MagnetAvailable = false
	c, _ := archiveWorld(t, marks.Emoji, s, map[string]any{"offers": []map[string]any{{"id": 4, "torrentId": 8}}})
	if l := labels(cardOf(t, c, nil)); len(l) != 0 {
		t.Fatalf("%q", l)
	}
	c, tools := archiveWorld(t, marks.Emoji, s, openOffers())
	tools.errs = map[string]error{"list_redownload_offers": errors.New("down")}
	if l := labels(cardOf(t, c, nil)); len(l) != 0 {
		t.Fatalf("an unreadable offer list leaves the card as it is: %q", l)
	}
}

func TestTheRemovalLine(t *testing.T) {
	k := card{t: storedRemoved().torrent(), d: storedRemoved()}
	k.d.Downloader, k.d.Torrent.Removal = "box", &removal{FilesKept: 1}
	got := texts(message(cardLines(k, marks.Text, t0)...))
	if last := got[len(got)-1]; last != "⊟ Removed from box · 1 file kept (library) · 0 deleted" {
		t.Fatalf("%q", last)
	}
	k.d.Torrent.Removal = &removal{FilesKept: 2, FilesRemoved: 2}
	if got := texts(message(cardLines(k, marks.Text, t0)...)); got[len(got)-1] != "⊟ Removed from box · 2 files kept (library) · 2 deleted" {
		t.Fatalf("%q", got)
	}
	k.d.Downloader = ""
	if got := texts(message(cardLines(k, marks.Text, t0)...)); got[len(got)-1] != "⊟ Removed from its client · 2 files kept (library) · 2 deleted" {
		t.Fatalf("%q", got)
	}
	k.d.Torrent.Removal = nil
	lacks(t, message(cardLines(k, marks.Text, t0)...), "Removed from")
	k.d.Torrent = nil
	lacks(t, message(cardLines(k, marks.Text, t0)...), "Removed from")
}

func TestTheMagnetComesAsOneMonospaceMessage(t *testing.T) {
	s := storedEpisode("imported")
	s.Torrent = &torrentRef{ID: 7, MagnetAvailable: true}
	c, tools := archiveWorld(t, marks.Emoji, s, nil)
	card := cardOf(t, c, nil)
	dataFits(t, card)
	m := pressNew(t, c, card, "🧲 Magnet")
	if len(m.Lines) != 1 || len(m.Lines[0]) != 1 || m.Lines[0][0] != (abi.ChatSpan{Text: duneMagnet, Style: abi.StyleCode}) || len(m.Buttons) != 0 {
		t.Fatalf("%+v", m)
	}
	if a := tools.args["get_torrent"]; len(a) != 1 || fmt.Sprint(a[0]) != "map[downloadId:1]" {
		t.Fatalf("%v", a)
	}
}

func TestThePrivateOrMissingMagnet(t *testing.T) {
	for _, c := range []struct {
		name    string
		torrent map[string]any
		err     error
		want    string
	}{
		{"private", map[string]any{"private": true, "magnet": "", "note": "private torrent"}, nil, "Private torrent: copy its magnet in the web UI."},
		{"private with a magnet", map[string]any{"private": true, "magnet": duneMagnet}, nil, "Private torrent: copy its magnet in the web UI."},
		{"none stored", map[string]any{"magnet": ""}, nil, "⚠️ No magnet is stored for this download."},
		{"unreadable", nil, errors.New("not_found: torrent not found"), "⚠️ Cannot read the magnet right now: not_found: torrent not found."},
		{"too long", map[string]any{"magnet": strings.Repeat("m", platform.Text+1)}, nil,
			"⚠️ This magnet is too long for a message: copy it in the web UI."},
	} {
		s := storedEpisode("imported")
		s.Torrent = &torrentRef{ID: 7, MagnetAvailable: true}
		w, tools := archiveWorld(t, marks.Emoji, s, nil)
		tools.results["get_torrent"] = c.torrent
		if c.err != nil {
			tools.errs = map[string]error{"get_torrent": c.err}
		}
		if got := strings.Join(texts(pressNew(t, w, cardOf(t, w, nil), "🧲 Magnet")), "\n"); got != c.want {
			t.Errorf("%s: %q", c.name, got)
		}
	}
	if m := magnetMessage(strings.Repeat("m", platform.Text), false, marks.Text); m.Lines[0][0].Style != abi.StyleCode ||
		len(m.Lines[0][0].Text) != platform.Text {
		t.Fatal("a magnet at the limit is sent whole")
	}
	if m := magnetMessage("magnet:?xt=a\nb", false, marks.Text); m.Lines[0][0].Text != "magnet:?xt=a b" {
		t.Fatalf("a magnet is one line: %q", m.Lines[0][0].Text)
	}
}

// archiveSamples are the card of a removed download and the magnet replies.
func archiveSamples() []sample {
	withMagnet := func() stored {
		s := storedEpisode("imported")
		s.Progress, s.Torrent = 1, &torrentRef{ID: 7, MagnetAvailable: true}
		return s
	}
	magnet := func(torrent map[string]any) renderFn {
		return func(t *testing.T, f marks.Family) abi.ChatMessage {
			c, tools := archiveWorld(t, f, withMagnet(), nil)
			tools.results["get_torrent"] = torrent
			return pressNew(t, c, cardOf(t, c, nil), marks.Of(f, marks.ActionMagnet)+" Magnet")
		}
	}
	return []sample{
		{typ: "card", name: "removed", title: "Card · removed from its client, a re-download offered", render: func(t *testing.T, f marks.Family) abi.ChatMessage {
			c, _ := archiveWorld(t, f, storedRemoved(), openOffers())
			return cardOf(t, c, &action{Kind: actRefresh})
		}},
		{typ: "card", name: "magnet", title: "Card · imported, its magnet kept", render: func(t *testing.T, f marks.Family) abi.ChatMessage {
			c, _ := archiveWorld(t, f, withMagnet(), nil)
			return cardOf(t, c, &action{Kind: actRefresh})
		}},
		{typ: "magnet", name: "public", title: "Magnet · the link to copy", render: magnet(map[string]any{"magnet": duneMagnet})},
		{typ: "magnet", name: "private", title: "Magnet · a private torrent", render: magnet(map[string]any{"private": true})},
		{typ: "magnet", name: "none", title: "Magnet · none stored", render: magnet(map[string]any{})},
	}
}

func init() { sampleSets = append(sampleSets, archiveSamples) }

func TestFilesCountsEveryNumber(t *testing.T) {
	for n, want := range map[int]string{0: "0 files", 1: "1 file", 3: "3 files"} {
		if got := files(n); got != want {
			t.Errorf("files(%d) = %q, want %q", n, got, want)
		}
	}
}
