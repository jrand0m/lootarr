// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/chat/marks"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/keeper"
	"github.com/jrand0m/lootarr/internal/mcp"
	"github.com/jrand0m/lootarr/internal/queue"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

const episodeRelease = "Family.Guy.S18E02.1080p.WEB.x264-TBS[TGx]"

// offered is the event of an offer to fetch the episode again; title names
// the item ("" when the event does not).
func offered(title string) domain.Event {
	ref := domain.ItemRef{Kind: domain.KindTV, ID: 3}
	return domain.Event{Type: domain.EvRedownloadOffered, Items: []domain.EventItem{{Ref: ref, Title: title}},
		Data: domain.RedownloadOfferData{Offer: 5, TorrentID: 7, Name: episodeRelease, Item: ref, Path: "/media/tv/Family Guy/S18E02.mkv"}}
}

// offerRunner is a runner whose tools answer an offer.
func offerRunner(t *testing.T, f marks.Family, allowed ...int64) (fixture, *fakeTools) {
	t.Helper()
	fx := newRunner(t, allowed...)
	tools := &fakeTools{results: map[string]any{"answer_redownload_offer": map[string]any{"state": "accepted", "downloadId": 12},
		"get_download": stored{ID: 12, Handle: "k7m2"}}}
	fx.r.conv.tools, fx.r.conv.family = tools, f
	return fx, tools
}

// offerMessageOf is the offer as user 1 receives it.
func offerMessageOf(t *testing.T, fx fixture, ev domain.Event) abi.ChatMessage {
	t.Helper()
	if err := fx.r.notify(context.Background(), ev); err != nil {
		t.Fatal(err)
	}
	p := pending(t, fx)
	if len(p) == 0 {
		t.Fatal("no offer sent")
	}
	return p[0].Message
}

func TestAnOfferGoesToEveryUserWithItsAnswers(t *testing.T) {
	fx, _ := offerRunner(t, marks.Emoji, 1, 2)
	if err := fx.r.notify(context.Background(), offered("Family Guy")); err != nil {
		t.Fatal(err)
	}
	p := pending(t, fx)
	if len(fx.r.wake) != 1 {
		t.Fatal("the sender is woken for the offers")
	}
	if len(p) != 2 || p[0].ChatID != 1 || p[1].ChatID != 2 || p[0].Coalesce != "offer:5" || !p[0].ExpiresAt.Equal(t0.Add(notifyTTL)) {
		t.Fatalf("%+v", p)
	}
	m := p[0].Message
	want := "📺 Family Guy: its file is missing. Re-download " + episodeRelease + " from the stored magnet?"
	if got := strings.Join(texts(m), "\n"); got != want {
		t.Fatalf("got %s", got)
	}
	if got := strings.Join(labels(m), "|"); got != "Re-download|Dismiss" || len(m.Buttons) != 1 {
		t.Fatal(got)
	}
	dataFits(t, m)
	if p[0].Message.Buttons[0][0].Data == p[1].Message.Buttons[0][0].Data {
		t.Fatal("each user gets buttons of their own")
	}
}

func TestAnOfferWithoutTheItemsNameNamesTheRelease(t *testing.T) {
	fx, _ := offerRunner(t, marks.Text, 1)
	m := offerMessageOf(t, fx, offered(""))
	if got := texts(m)[0]; !strings.HasPrefix(got, "▤ Family Guy S18E02: its file is missing.") {
		t.Fatal(got)
	}
}

func TestOffersAreAlwaysSentAndBrokenOnesNever(t *testing.T) {
	if !NotifyTypes(domain.EvRedownloadOffered) {
		t.Fatal("the bots hear offers")
	}
	fx, _ := offerRunner(t, marks.Emoji, 1)
	fx.r.conv.setup.Notify = nil
	bad := offered("x")
	bad.Data = "not an offer"
	if err := fx.r.notify(context.Background(), bad); err != nil || len(pending(t, fx)) != 0 {
		t.Fatalf("%v", err)
	}
	if err := fx.r.notify(context.Background(), offered("x")); err != nil || len(pending(t, fx)) != 1 {
		t.Fatalf("no group needed: %v", err)
	}
	nobody, _ := offerRunner(t, marks.Emoji)
	if err := nobody.r.notify(context.Background(), offered("x")); err != nil || len(pending(t, nobody)) != 0 {
		t.Fatalf("%v", err)
	}
}

func TestAcceptingAnOfferReDownloads(t *testing.T) {
	fx, tools := offerRunner(t, marks.Emoji, 1)
	m := offerMessageOf(t, fx, offered("Family Guy"))
	done := tap(t, fx.r.conv, m, "Re-download")
	if a := tools.args["answer_redownload_offer"]; len(a) != 1 || fmt.Sprint(a[0]) != "map[answer:accept offerId:5]" {
		t.Fatalf("%v", a)
	}
	if a := tools.args["get_download"]; len(a) != 1 || fmt.Sprint(a[0]) != "map[id:12]" {
		t.Fatalf("%v", a)
	}
	if got := strings.Join(texts(done), "\n"); got != "✅ Re-downloading Family Guy S18E02 · k7m2" {
		t.Fatal(got)
	}
	if done.Lines[0][len(done.Lines[0])-1].Style != abi.StyleCode {
		t.Fatal("the handle is code")
	}
	if o, _ := fx.r.conv.handle(t.Context(), press(t, m, "Dismiss", 1)); o.ack == nil || o.ack.Text != "Already done." {
		t.Fatalf("one answer per offer message: %+v", o.ack)
	}
}

func TestDismissingAndFailedAnswers(t *testing.T) {
	fx, tools := offerRunner(t, marks.Emoji, 1)
	tools.results["answer_redownload_offer"] = map[string]any{"state": "dismissed"}
	m := offerMessageOf(t, fx, offered("Family Guy"))
	if got := strings.Join(texts(tap(t, fx.r.conv, m, "Dismiss")), "\n"); got != "Dismissed: lootarr does not download it again." {
		t.Fatal(got)
	}
	if a := tools.args["answer_redownload_offer"]; fmt.Sprint(a[0]) != "map[answer:dismiss offerId:5]" || len(tools.args["get_download"]) != 0 {
		t.Fatalf("%v", a)
	}
	for _, c := range []struct {
		results map[string]any
		errs    map[string]error
		want    string
	}{
		{nil, map[string]error{"answer_redownload_offer": errors.New("the offer is already answered")}, "🚫 the offer is already answered."},
		{map[string]any{"answer_redownload_offer": map[string]any{"state": "accepted"}}, nil, "✅ Re-downloading Family Guy S18E02"},
		{nil, map[string]error{"get_download": errors.New("gone")}, "✅ Re-downloading Family Guy S18E02"},
	} {
		fx, tools := offerRunner(t, marks.Emoji, 1)
		for k, v := range c.results {
			tools.results[k] = v
		}
		tools.errs = c.errs
		m := offerMessageOf(t, fx, offered("Family Guy"))
		if got := strings.Join(texts(tap(t, fx.r.conv, m, "Re-download")), "\n"); got != c.want {
			t.Errorf("%q, want %q", got, c.want)
		}
	}
}

func TestTheArchiveReadsTheToolsShapes(t *testing.T) {
	var l offerList
	roundTrip(t, mcp.OffersOut{Offers: []keeper.OfferView{{ID: 5, TorrentID: 7, Name: "A", State: "open"}}}, &l)
	if len(l.Offers) != 1 || l.Offers[0] != (offerItem{ID: 5, TorrentID: 7, Name: "A"}) {
		t.Fatalf("%+v", l)
	}
	var answered struct {
		DownloadID int64 `json:"downloadId"`
	}
	roundTrip(t, mcp.OfferAnswerOut{State: "accepted", DownloadID: 12}, &answered)
	if answered.DownloadID != 12 {
		t.Fatalf("%+v", answered)
	}
	var tr struct {
		Magnet  string `json:"magnet"`
		Private bool   `json:"private"`
	}
	roundTrip(t, mcp.TorrentDetailOut{TorrentOut: mcp.TorrentOut{Private: true}, Magnet: "m"}, &tr)
	if tr.Magnet != "m" || !tr.Private {
		t.Fatalf("%+v", tr)
	}
	var s stored
	roundTrip(t, map[string]any{"torrent": queue.TorrentRef{ID: 7, MagnetAvailable: true, Private: true,
		Removal: &store.TorrentRemoval{Reason: "r", FilesRemoved: 1, FilesKept: 2}}}, &s)
	if s.Torrent == nil || *s.Torrent.Removal != (removal{Reason: "r", FilesRemoved: 1, FilesKept: 2}) || s.Torrent.ID != 7 ||
		!s.Torrent.MagnetAvailable || !s.Torrent.Private {
		t.Fatalf("%+v", s.Torrent)
	}
}

// offerSamples are the offer and its answers.
func offerSamples() []sample {
	answered := func(label string, state string) renderFn {
		return func(t *testing.T, f marks.Family) abi.ChatMessage {
			fx, tools := offerRunner(t, f, 1)
			tools.results["answer_redownload_offer"] = map[string]any{"state": state, "downloadId": 12}
			return tap(t, fx.r.conv, offerMessageOf(t, fx, offered("Family Guy")), label)
		}
	}
	return []sample{
		{typ: "offer", name: "offered", title: "Re-download · its file is missing", render: func(t *testing.T, f marks.Family) abi.ChatMessage {
			fx, _ := offerRunner(t, f, 1)
			return offerMessageOf(t, fx, offered("Family Guy"))
		}},
		{typ: "offer", name: "accepted", title: "Re-download · accepted", render: answered("Re-download", "accepted")},
		{typ: "offer", name: "dismissed", title: "Re-download · dismissed", render: answered("Dismiss", "dismissed")},
	}
}

func init() { sampleSets = append(sampleSets, offerSamples) }

func TestAnOfferWhoseButtonsCannotBeStoredIsNotSent(t *testing.T) {
	fx, _ := offerRunner(t, marks.Emoji, 1)
	withoutTokens(t)
	if err := fx.r.notify(context.Background(), offered("x")); err == nil || len(pending(t, fx)) != 0 {
		t.Fatalf("%v", err)
	}
}
