// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jrand0m/lootarr/internal/chat/marks"
	"github.com/jrand0m/lootarr/internal/plaintext"
	"github.com/jrand0m/lootarr/internal/rescuer"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// The download card: one download of lootarr's with its line, its facts
// and what can be done with it. Info buttons, /info, every Open and the
// priority flow open the same card.

// stored is the part of get_download the card shows.
type stored struct {
	ID             int64      `json:"id"`
	Downloader     string     `json:"downloader"`
	Protocol       string     `json:"protocol"`
	Kind           string     `json:"kind"`
	Title          string     `json:"title"`
	Handle         string     `json:"handle"`
	State          string     `json:"state"`
	Progress       float64    `json:"progress"`
	Size           int64      `json:"size"`
	Downloaded     int64      `json:"downloaded"`
	Speed          int64      `json:"speed"`
	UpSpeed        int64      `json:"upSpeed"`
	Ratio          float64    `json:"ratio"`
	ETA            int64      `json:"eta"`
	Peers          int        `json:"peers"`
	Category       string     `json:"category"`
	Held           bool       `json:"held"`
	StatusReason   string     `json:"statusReason"`
	AddedAt        time.Time  `json:"addedAt"`
	LastActivityAt *time.Time `json:"lastActivityAt"`

	// The torrent record of a torrent download, when the archive has one.
	Torrent *torrentRef `json:"torrent"`
}

// torrent is the stored download as a line source, for when the clients
// do not list it.
func (s stored) torrent() torrent {
	return torrent{Name: s.Title, Kind: s.Kind, State: s.State, Progress: s.Progress, Speed: s.Speed, UpSpeed: s.UpSpeed, ETA: s.ETA,
		DownloadID: s.ID, Handle: s.Handle}
}

// card is what the card shows: the line's torrent, the stored download and
// the rescue's view of it (nil when it could not be read).
type card struct {
	t     torrent
	d     stored
	v     *rescuer.View
	el    *rescuer.Eligibility
	where string // the client's name, for the last-known note

	offer *offerItem // the open re-download offer of a removed download
}

// prioritised reports a download with a running priority.
func (k card) prioritised() bool { return k.v != nil && k.v.ID != 0 }

// cardLines are the card's text (pure): the line, the release name, then
// the facts that are known, the priority step and the notes.
func cardLines(k card, f marks.Family, now time.Time) [][]abi.ChatSpan {
	l := lineOf(k.t)
	facts := []string{
		joinFacts(k.quality(), sizeText(k.d.Size), doneText(k.d.Downloaded)),
		joinFacts(k.d.Downloader, k.queueText()),
		k.swarmText(now),
		k.speedText(l, f),
		ratioText(l, k.d.Ratio),
		k.timesText(now),
	}
	lines := [][]abi.ChatSpan{renderLine(l, f)}
	for _, s := range append([]string{k.d.Title}, facts...) {
		if s != "" {
			lines = append(lines, line(plain(s)))
		}
	}
	return slices.Concat(lines, k.removalLines(f), k.notes(f))
}

func (k card) quality() string {
	if k.v == nil {
		return ""
	}
	return k.v.Quality
}

func sizeText(b int64) string {
	if b <= 0 {
		return ""
	}
	return size(b)
}

func doneText(b int64) string {
	if b <= 0 {
		return ""
	}
	return size(b) + " done"
}

// queueText is where the download waits in its client.
func (k card) queueText() string {
	switch {
	case k.v == nil:
		return ""
	case k.v.NoQueue:
		return "no queue"
	case k.v.QueuePosition > 0:
		return fmt.Sprintf("position %d in the queue", k.v.QueuePosition)
	}
	return ""
}

// swarmText is a torrent's seeders, peers and last tracker count.
func (k card) swarmText(now time.Time) string {
	if k.d.Protocol != "torrent" || k.v == nil {
		return ""
	}
	parts := []string{fmt.Sprintf("%d seeders", k.v.Seeders.Connected), fmt.Sprintf("%d peers", k.d.Peers)}
	if s := k.v.Seeders; s.Scraped != nil && s.ScrapedAt != nil {
		parts = append(parts, fmt.Sprintf("%d on the trackers %s ago", *s.Scraped, eta(int64(now.Sub(*s.ScrapedAt).Seconds()))))
	}
	return joinFacts(parts...)
}

// speedText is the speeds and the time left that are not zero.
func (k card) speedText(l dlLine, f marks.Family) string {
	var parts []string
	if l.Speed > 0 {
		parts = append(parts, marks.Of(f, marks.SpeedDown)+" "+rate(l.Speed))
	}
	if l.UpSpeed > 0 {
		parts = append(parts, marks.Of(f, marks.SpeedUp)+" "+rate(l.UpSpeed))
	}
	if l.Status == marks.StatusDownloading && l.ETA > 0 {
		parts = append(parts, eta(l.ETA)+" left")
	}
	return joinFacts(parts...)
}

// ratioText is the share ratio of a finished download.
func ratioText(l dlLine, ratio float64) string {
	if !slices.Contains([]string{marks.StatusSeeding, marks.StatusCompleted}, l.Status) {
		return ""
	}
	return fmt.Sprintf("Ratio %.1f", ratio)
}

// timesText is when the download was added and last active.
func (k card) timesText(now time.Time) string {
	var parts []string
	if !k.d.AddedAt.IsZero() {
		parts = append(parts, "Added "+k.d.AddedAt.In(now.Location()).Format("2 Jan 15:04")+" ("+ago(k.d.AddedAt, now)+")")
	}
	if k.d.LastActivityAt != nil {
		parts = append(parts, "active "+ago(*k.d.LastActivityAt, now))
	}
	return joinFacts(parts...)
}

func ago(t, now time.Time) string { return eta(int64(now.Sub(t).Seconds())) + " ago" }

// notes are the priority step, why it cannot be prioritised and what to
// know: the last known state, a hold, the status reason.
func (k card) notes(f marks.Family) [][]abi.ChatSpan {
	var out [][]abi.ChatSpan
	if k.prioritised() {
		out = append(out, line(bold(marks.Of(f, marks.ActionPriority)+" "+stepText(k.v.Step))))
	} else if k.el != nil && !k.el.OK {
		out = append(out, line(plain(notEligibleText(k.el.Reason))))
	}
	if k.t.Stale {
		out = append(out, line(plain(marks.Of(f, marks.NoteWarning)+" Last known state: cannot reach "+k.where)))
	}
	if k.d.Held || k.d.Category == "hold" {
		out = append(out, line(plain(marks.Of(f, marks.NoteInfo)+" On hold")))
	}
	if k.d.StatusReason != "" {
		out = append(out, line(plain(marks.Of(f, marks.NoteWarning)+" "+k.d.StatusReason)))
	}
	return out
}

// stepText says where a priority's rescue stands.
func stepText(step string) string { return cmp.Or(stepTexts[step], "Priority") }

// fitCaption cuts the release name (the second line) so the text fits
// limit; other lines are short and stay whole (pure).
func fitCaption(lines [][]abi.ChatSpan, limit int) [][]abi.ChatSpan {
	over := linesLen(lines) - limit
	if over <= 0 || len(lines) < 2 {
		return lines
	}
	lines = slices.Clone(lines)
	name := lines[1][0].Text
	room := max(len([]rune(name))-over-1, 0)
	lines[1] = line(abi.ChatSpan{Text: plaintext.Clean(name, room, false)})
	return lines
}

// readCard reads a download's card; gone reports a download lootarr no
// longer has.
func (c *conv) readCard(ctx context.Context, id int64) (k card, gone bool, err error) {
	if err := c.call(ctx, "get_download", map[string]any{"id": id}, &k.d); err != nil {
		code, _ := codeOf(err)
		return k, code == "not_found", err
	}
	k.t, k.where = k.d.torrent(), k.d.Downloader
	var st torrentStatus // without the clients' list the stored state stands
	if c.call(ctx, "list_client_torrents", map[string]any{"downloadIds": []int64{id}}, &st) == nil && len(st.Items) > 0 {
		k.t = st.Items[0]
	}
	var l rescuer.Listing // without the rescue's view the card has no priority part
	if c.call(ctx, "list_priorities", map[string]any{"downloadId": id}, &l) == nil {
		k.v, k.el = l.Download, l.Eligible
	}
	k.offer = c.openOffer(ctx, k.d.Torrent)
	return k, false, nil
}

// cardView is the card of a's download; a.From is the view Back returns to.
func (c *conv) cardView(ctx context.Context, u abi.ChatUpdate, a action) (abi.ChatMessage, error) {
	k, gone, err := c.readCard(ctx, a.Download)
	switch {
	case gone:
		return warnSay(c.family, "This download is gone."), nil
	case err != nil:
		return warnSay(c.family, "Cannot read the download right now: "+toolError(err)), nil
	}
	v := c.view(ctx, u, k.t.Picture, a)
	// Every card fits a caption, so it reads the same whether its picture
	// arrives or not.
	v.m.Lines = fitCaption(cardLines(k, c.family, c.now()), platform.Caption)
	at := action{Download: a.Download, From: a.From, InCard: true}
	c.cardButtons(v, k, at)
	if v.err == nil && k.prioritised() {
		var rows [][]abi.ChatButton
		rows, v.err = c.prioButtons(ctx, u, *k.v, "")
		v.m.Buttons = append(v.m.Buttons, rows...)
	}
	c.archiveButtons(v, k, at)
	c.cardTail(v, k, at)
	return v.done()
}

// cardButtons are Pause or Resume and Prioritise.
func (c *conv) cardButtons(v *view, k card, at action) {
	switch {
	case k.t.Paused:
		v.row(v.button(marks.Of(c.family, marks.ActionResume)+" Resume", with(at, actDlResume)))
	case !finishedLine(k.t):
		v.row(v.button(marks.Of(c.family, marks.StatusPaused)+" Pause", with(at, actDlPause)))
	}
	if !k.prioritised() && k.el != nil && k.el.OK {
		v.row(v.button(marks.Of(c.family, marks.ActionPriority)+" Prioritise", with(at, actPrioritise)))
	}
}

// cardTail are Remove and, when the card was opened from a list, Back.
func (c *conv) cardTail(v *view, k card, at action) {
	if l := lineOf(k.t); l.Status != marks.StatusRemoved {
		remove := with(at, actDlRemove)
		remove.Title = l.Name
		v.row(v.button(marks.Of(c.family, marks.ActionRemove)+" Remove", remove))
	}
	if at.From != nil {
		v.row(v.button(marks.Of(c.family, marks.NavBack)+" Back", *at.From))
	}
}

// with is a copy of a doing kind.
func with(a action, kind string) action {
	a.Kind = kind
	return a
}

// removeConfirm asks to confirm removing a download from its client, with
// buttons that work once, together, for two minutes.
func (c *conv) removeConfirm(ctx context.Context, u abi.ChatUpdate, a action) (abi.ChatMessage, error) {
	m := message(line(plain("Remove "), bold(a.Title), plain(" from its download client?")),
		line(plain("These buttons work for two minutes.")))
	group, err := newToken(randReader)
	if err != nil {
		return m, err
	}
	do := action{Kind: actDlRemoveDo, Download: a.Download, Title: a.Title}
	keep, del := do, do
	del.DeleteFiles = true
	m.Buttons, err = c.buttons(ctx, u, confirmTTL, group, []labeled{
		{marks.Of(c.family, marks.ActionRemove) + " Remove, keep the data", keep},
		{marks.Of(c.family, marks.ActionRemove) + " Remove and delete the data", del},
		{"Cancel", action{Kind: actCancel}},
	})
	return m, err
}

// removeDownload removes a confirmed download from its client.
func (c *conv) removeDownload(ctx context.Context, a action) (abi.ChatMessage, error) {
	var ignored any
	if err := c.call(ctx, "remove_download", map[string]any{"id": a.Download, "deleteFiles": a.DeleteFiles}, &ignored); err != nil {
		return refusedSay(c.family, toolError(err)), nil
	}
	data := "The data is kept."
	if a.DeleteFiles {
		data = "The data is deleted."
	}
	return message(line(bold(marks.Of(c.family, marks.ActionRemove)+" Removed "+a.Title)), line(plain(data))), nil
}

// infoKeyboard is one info button per shown line with a handle, four a
// row, each opening the card with Back to /status.
func (c *conv) infoKeyboard(ctx context.Context, u abi.ChatUpdate, shown []torrent) ([][]abi.ChatButton, error) {
	v := c.view(ctx, u, "", action{})
	var row []abi.ChatButton
	for _, t := range shown {
		if t.Handle == "" || t.DownloadID == 0 {
			continue
		}
		row = append(row, v.button(marks.Of(c.family, marks.NoteInfo)+" "+t.Handle, action{Kind: actCard, Download: t.DownloadID,
			From: &action{Kind: actRefresh}}))
		if len(row) == infoPerRow {
			v.row(row...)
			row = nil
		}
	}
	v.row(row...)
	return v.m.Buttons, v.err
}

// infoPerRow is how many info buttons share a row.
const infoPerRow = 4
