// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rotator

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/rotation"
	"github.com/jrand0m/lootarr/internal/store"
)

// Threshold bounds of a downplay, in KiB/s.
const (
	DefaultThresholdKiB = rotation.DownplayThreshold / 1024
	MaxThresholdKiB     = 102400
)

// ErrThreshold reports a downplay threshold out of bounds.
var ErrThreshold = fmt.Errorf("thresholdKiB must be between 1 and %d", MaxThresholdKiB)

// DownplayRequest asks for a downplay; a dry run only plans.
type DownplayRequest struct {
	DryRun       bool `json:"dryRun"`
	ThresholdKiB int  `json:"thresholdKiB"` // 0 = the default
}

// threshold is the requested threshold in KiB/s, the default for 0.
func (r DownplayRequest) threshold() (int, error) {
	if r.ThresholdKiB < 0 || r.ThresholdKiB > MaxThresholdKiB {
		return 0, ErrThreshold
	}
	return cmp.Or(r.ThresholdKiB, DefaultThresholdKiB), nil
}

// Moved is one download a downplay moved, as it was before the move.
type Moved struct {
	ID       int64  `json:"id"`
	Title    string `json:"title"`
	Speed    int64  `json:"speed"`    // B/s
	Position int    `json:"position"` // client queue position, 1 = top
}

// ClientDownplay is what a downplay did in one client, or why it skipped it.
type ClientDownplay struct {
	Downloader domain.ObjectKey `json:"downloader"`
	Downplayed []Moved          `json:"downplayed"`
	Promoted   []Moved          `json:"promoted"`
	Skipped    string           `json:"skipped,omitempty"`
}

// DownplayResult is a downplay over every client.
type DownplayResult struct {
	DryRun       bool             `json:"dryRun"`
	ThresholdKiB int              `json:"thresholdKiB"`
	Downplayed   int              `json:"downplayed"`
	Promoted     int              `json:"promoted"`
	Clients      []ClientDownplay `json:"clients"`
}

func (r *DownplayResult) add(c ClientDownplay) {
	r.Clients = append(r.Clients, c)
	r.Downplayed += len(c.Downplayed)
	r.Promoted += len(c.Promoted)
}

// Summary says in one line what the downplay did (or would do, for a dry
// run) and which clients it skipped.
func (r DownplayResult) Summary() string {
	text := fmt.Sprintf("downplayed %d, moved up %d (below %d KiB/s)", r.Downplayed, r.Promoted, r.ThresholdKiB)
	if r.DryRun {
		text = fmt.Sprintf("dry run: would downplay %d, move up %d (below %d KiB/s)", r.Downplayed, r.Promoted, r.ThresholdKiB)
	}
	var skipped []string
	for _, c := range r.Clients {
		if c.Skipped != "" {
			skipped = append(skipped, string(c.Downloader)+": "+c.Skipped)
		}
	}
	if len(skipped) > 0 {
		text += "; skipped " + strings.Join(skipped, ", ")
	}
	return text
}

// downplayedEvent is the History record of a run: the result with a title
// and a one-line message.
type downplayedEvent struct {
	DownplayResult
	Title   string `json:"title"`
	Message string `json:"message"`
}

func eventOf(r DownplayResult) downplayedEvent {
	return downplayedEvent{DownplayResult: r, Title: fmt.Sprintf("Downplayed %d · moved up %d", r.Downplayed, r.Promoted), Message: r.Summary()}
}

// acted: something moved or a client was left out.
func (r DownplayResult) acted() bool {
	return r.Downplayed+r.Promoted > 0 || slices.ContainsFunc(r.Clients, func(c ClientDownplay) bool { return c.Skipped != "" })
}

// Downplay sends the downloads that hold a client's active slots without
// delivering to the bottom of its queue and moves as many downloads next in
// line to the top. The rotation records follow, so a live rotation keeps the
// result; a dry run only plans.
func (s *Service) Downplay(ctx context.Context, req DownplayRequest) (DownplayResult, error) {
	kib, err := req.threshold()
	if err != nil {
		return DownplayResult{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	recs, err := s.d.Store.All(ctx)
	if err != nil {
		return DownplayResult{}, err
	}
	list, err := s.eligible(ctx)
	if err != nil {
		return DownplayResult{}, err
	}
	res := DownplayResult{DryRun: req.DryRun, ThresholdKiB: kib, Clients: []ClientDownplay{}}
	var save []rotation.Record
	for _, g := range groupsOf(s.present(list)) {
		c, recsOut := s.downplayClient(ctx, g, recs, int64(kib)*1024, req.DryRun)
		res.add(c)
		save = append(save, recsOut...)
	}
	if req.DryRun {
		return res, nil
	}
	if err := s.d.Store.Save(ctx, append(save, unmarked(recs, save)...)); err != nil {
		return res, err
	}
	if res.acted() {
		_, _ = s.d.Pub.Publish(domain.Event{Type: domain.EvQueueDownplayed, Actor: "user", Data: eventOf(res)})
	}
	return res, nil
}

// group is one client's downloads.
type group struct {
	key  domain.ObjectKey
	list []store.StoredDownload
}

// groupsOf groups downloads by client, clients in key order.
func groupsOf(list []store.StoredDownload) []group {
	var out []group
	for _, d := range list {
		i := slices.IndexFunc(out, func(g group) bool { return g.key == d.Downloader })
		if i < 0 {
			out, i = append(out, group{key: d.Downloader}), len(out)
		}
		out[i].list = append(out[i].list, d)
	}
	slices.SortFunc(out, func(a, b group) int { return cmp.Compare(a.key, b.key) })
	return out
}

func (s *Service) downplayClient(ctx context.Context, g group, recs map[int64]rotation.Record, threshold int64, dry bool) (ClientDownplay, []rotation.Record) {
	out := ClientDownplay{Downloader: g.key, Downplayed: []Moved{}, Promoted: []Moved{}}
	v, why := s.probe(ctx, g.key, g.list)
	if why != "" {
		out.Skipped = why
		return out, nil
	}
	cands, clientIDs := s.candidates(v, recs)
	plan := rotation.Downplay(s.d.Now(), threshold, cands)
	failed := map[int64]bool{}
	if !dry {
		failed = s.applyDownplay(ctx, v, plan, clientIDs)
	}
	moved := movedOf(g.list, cands, failed)
	out.Downplayed, out.Promoted = moved(plan.Down), moved(plan.Up)
	return out, slices.DeleteFunc(plan.Records, func(r rotation.Record) bool { return failed[r.DownloadID] })
}

// applyDownplay sends the downplayed downloads to the bottom, in queue
// order, then the promoted ones to the top unless they hold it already; it
// returns the downloads whose move failed.
func (s *Service) applyDownplay(ctx context.Context, v clientView, plan rotation.DownplayPlan, clientIDs map[int64]string) map[int64]bool {
	failed := map[int64]bool{}
	try := func(id int64, p plugin.Priority) {
		if s.move(ctx, v.dl, clientIDs[id], p) != nil {
			failed[id] = true
		}
	}
	for _, id := range plan.Down {
		try(id, plugin.PrioBottom)
	}
	if onTop(v, ids(plan.Up, clientIDs)) {
		return failed
	}
	for _, id := range slices.Backward(plan.Up) {
		try(id, plugin.PrioTop)
	}
	return failed
}

// movedOf describes moved downloads as they were before the move, leaving out
// the failed ones.
func movedOf(list []store.StoredDownload, cands []rotation.Candidate, failed map[int64]bool) func([]int64) []Moved {
	titles := map[int64]string{}
	for _, d := range list {
		titles[d.ID] = d.Title
	}
	live := map[int64]rotation.Live{}
	for _, c := range cands {
		live[c.DownloadID] = c.Live
	}
	return func(order []int64) []Moved {
		out := []Moved{}
		for _, id := range order {
			if !failed[id] {
				out = append(out, Moved{ID: id, Title: titles[id], Speed: live[id].Speed, Position: live[id].QueuePos})
			}
		}
		return out
	}
}

// unmarked clears the downplay mark of every record a run did not write: a
// run replaces the marks of the one before.
func unmarked(recs map[int64]rotation.Record, written []rotation.Record) []rotation.Record {
	var out []rotation.Record
	for id, r := range recs {
		if !r.DownplayedAt.IsZero() && !slices.ContainsFunc(written, func(w rotation.Record) bool { return w.DownloadID == id }) {
			r.DownplayedAt = time.Time{}
			out = append(out, r)
		}
	}
	return out
}

type dropEvents struct{}

func (dropEvents) Publish(ev domain.Event) (domain.Event, error) { return ev, nil }

// OrderItem is one download's place in its client queue.
type OrderItem struct {
	ID         int64 `json:"id"`
	Position   int   `json:"position"`             // 1 = top
	Downplayed bool  `json:"downplayed,omitempty"` // sent down by the last downplay and not running since
}

// OrderClient says whether a client has a queue lootarr can reorder.
type OrderClient struct {
	Downloader domain.ObjectKey `json:"downloader"`
	Queue      bool             `json:"queue"`
	Reason     string           `json:"reason,omitempty"`
}

// Order is the client queue positions of lootarr's active torrents.
type Order struct {
	Items   []OrderItem   `json:"items"`
	Clients []OrderClient `json:"clients"`
}

// Order reads each client's queue once for lootarr's active torrents (held
// ones and every kind included: it only reads).
func (s *Service) Order(ctx context.Context) (Order, error) {
	recs, err := s.d.Store.All(ctx)
	if err != nil {
		return Order{}, err
	}
	all, err := s.d.Active(ctx)
	if err != nil {
		return Order{}, err
	}
	out := Order{Items: []OrderItem{}, Clients: []OrderClient{}}
	var torrents []store.StoredDownload
	for _, d := range all {
		if d.Protocol == domain.ProtoTorrent {
			torrents = append(torrents, d)
		}
	}
	for _, g := range groupsOf(torrents) {
		v, why := s.probe(ctx, g.key, g.list)
		out.Clients = append(out.Clients, OrderClient{Downloader: g.key, Queue: why == "", Reason: why})
		if why == "" {
			out.Items = append(out.Items, positions(v, recs)...)
		}
	}
	return out, nil
}

func positions(v clientView, recs map[int64]rotation.Record) []OrderItem {
	var out []OrderItem
	for _, d := range v.group {
		sn, ok := v.snaps[lower(d.DownloadID)]
		if ok && sn.QueuePos > 0 {
			out = append(out, OrderItem{ID: d.ID, Position: sn.QueuePos, Downplayed: marked(recs[d.ID], sn)})
		}
	}
	return out
}

// marked: downplayed, still waiting, and the client does not run it.
func marked(r rotation.Record, sn plugin.Snapshot) bool {
	return !r.DownplayedAt.IsZero() && r.Phase == rotation.Waiting && !liveOf(sn, r).Running
}

// Unmark clears a download's downplay mark (the user moved it).
func (s *Service) Unmark(ctx context.Context, id int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	recs, err := s.d.Store.All(ctx)
	r, ok := recs[id]
	if err == nil && ok && !r.DownplayedAt.IsZero() {
		r.DownplayedAt = time.Time{}
		err = s.d.Store.Save(ctx, []rotation.Record{r})
	}
	if err != nil {
		s.d.Log.Warn("downplay: unmark failed", "download", id, "err", err)
	}
}
