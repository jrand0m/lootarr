// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rescuer

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/rescue"
	"github.com/jrand0m/lootarr/internal/rotation"
	"github.com/jrand0m/lootarr/internal/rotator"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/testkit"
)

var t0 = time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)

var errBoom = errors.New("boom")

const mib = 1 << 20

var (
	dune     = domain.ItemRef{Kind: domain.KindMovie, ID: 1}
	duneItem = domain.EventItem{Ref: dune, Title: "Dune: Part Two"}
	l2160    = rescue.Level{Name: "2160p", Rank: 4}
	l1080    = rescue.Level{Name: "1080p", Rank: 3}
	qualityQ = domain.Reason{RuleID: "quality.not_allowed", Category: domain.ReasonPreference, Message: "quality not allowed"}
	tooSmall = domain.Reason{RuleID: "size.min", Category: domain.ReasonPermanent, Message: "too small", Summary: "Too small"}
	unsafe   = domain.Reason{RuleID: "payload.dangerous", Category: domain.ReasonSafety, Message: "dangerous payload"}
)

type fakeMover struct {
	seen     map[int64]rotator.Seen
	pins     [][]int64
	bottoms  []int64
	scrape   map[int64]rotator.Scraped
	scraped  [][]int64
	noQueue  map[int64]bool
	holds    map[string]string
	holdCats [][]string
	lookErr  error
	pinErr   error
	scrapErr error
}

func (m *fakeMover) Look(_ context.Context, ids []int64) (map[int64]rotator.Seen, error) {
	out := map[int64]rotator.Seen{}
	for _, id := range ids {
		if s, ok := m.seen[id]; ok {
			out[id] = s
		}
	}
	return out, m.lookErr
}

func (m *fakeMover) Pin(_ context.Context, ids []int64) (map[int64]bool, error) {
	m.pins = append(m.pins, append([]int64{}, ids...))
	return m.noQueue, m.pinErr
}

func (m *fakeMover) Bottom(_ context.Context, id int64) error {
	m.bottoms = append(m.bottoms, id)
	return nil
}

func (m *fakeMover) ScrapeNow(_ context.Context, ids []int64) (map[int64]rotator.Scraped, error) {
	m.scraped = append(m.scraped, ids)
	out := map[int64]rotator.Scraped{}
	for _, id := range ids {
		if r, ok := m.scrape[id]; ok {
			out[id] = r
		}
	}
	return out, m.scrapErr
}

func (m *fakeMover) Holds(_ context.Context, _ domain.ObjectKey, cats []string, hash string) (string, bool) {
	m.holdCats = append(m.holdCats, cats)
	id, ok := m.holds[strings.ToLower(hash)]
	return id, ok
}

type fakeQueue struct {
	dls        map[int64]store.StoredDownload
	levels     map[int64]rescue.Level
	superseded []int64
	next       int64
	err        error
}

func (q *fakeQueue) Download(_ context.Context, id int64) (store.StoredDownload, bool, error) {
	d, ok := q.dls[id]
	return d, ok, q.err
}

func (q *fakeQueue) Unfinished(context.Context) ([]store.StoredDownload, error) {
	var out []store.StoredDownload
	for i := int64(1); i <= q.next+100; i++ {
		if d, ok := q.dls[i]; ok && d.State != domain.StateCompleted {
			out = append(out, d)
		}
	}
	return out, q.err
}

func (q *fakeQueue) Level(_ context.Context, d store.StoredDownload) (rescue.Level, error) {
	return q.levels[d.ID], nil
}

func (q *fakeQueue) Supersede(_ context.Context, id int64, _ string) error {
	q.superseded = append(q.superseded, id)
	delete(q.dls, id)
	return nil
}

// add puts a download in the queue.
func (q *fakeQueue) add(id int64, title string, lvl rescue.Level, links ...domain.ItemRef) store.StoredDownload {
	d := store.StoredDownload{Download: domain.Download{ID: id, DownloadID: fmt.Sprintf("hash%d", id), Downloader: "qb", Title: title,
		Protocol: domain.ProtoTorrent, Kind: domain.KindMovie, State: domain.StateQueued, GrabID: id * 10, AddedAt: t0, Category: "movies"}}
	for _, l := range links {
		d.Links = append(d.Links, domain.DownloadLink{Item: l})
	}
	q.dls[id], q.levels[id] = d, lvl
	q.next = max(q.next, id)
	return d
}

type search struct {
	unit  rescue.Unit
	fresh bool
}

type fakeKinds struct {
	q        *fakeQueue
	now      *time.Time
	unit     rescue.Unit
	found    []automation.Decided // what the indexers answer, sent anew or not
	wider    []automation.Decided
	sum      automation.Summary
	err      error
	searches []search
	grabs    []automation.HintGrab
	grabRels []string
	grabErr  map[string]error
	unitErr  error
}

func (k *fakeKinds) Unit(_ context.Context, d store.StoredDownload) (rescue.Unit, domain.EventItem, error) {
	return k.unit, duneItem, k.unitErr
}

func (k *fakeKinds) Search(_ context.Context, u rescue.Unit, _ int64, fresh bool) ([]automation.Decided, automation.Summary, error) {
	k.searches = append(k.searches, search{u, fresh})
	if u.EpisodeID == 0 && k.unit.EpisodeID != 0 {
		return k.wider, k.sum, k.err
	}
	return k.found, k.sum, k.err
}

func (k *fakeKinds) Grab(_ context.Context, _ rescue.Unit, rel domain.Release, h automation.HintGrab) (domain.Grab, automation.Decided, error) {
	k.grabs = append(k.grabs, h)
	k.grabRels = append(k.grabRels, rel.ID)
	if err := k.grabErr[rel.ID]; err != nil {
		return domain.Grab{}, automation.Decided{}, err
	}
	id := k.q.next + 1
	d := k.q.add(id, rel.Title, rescue.Level{}, dune)
	d.AddedAt = *k.now
	k.q.dls[id] = d
	return domain.Grab{ID: d.GrabID, Release: rel}, automation.Decided{Release: rel}, nil
}

type fakeJobs struct{ on map[string]bool }

func (j *fakeJobs) SetEnabled(name string, on bool) error { j.on[name] = on; return nil }

type env struct {
	t    *testing.T
	dir  string
	st   *store.Store
	svc  *Service
	mv   *fakeMover
	q    *fakeQueue
	k    *fakeKinds
	jobs *fakeJobs
	rec  *testkit.Recorder
	logs bytes.Buffer
	now  time.Time
	max  int
	mode domain.KindMode
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, dir: t.TempDir(), now: t0, max: 3, mode: domain.ModeActive, rec: &testkit.Recorder{},
		mv: &fakeMover{seen: map[int64]rotator.Seen{}, scrape: map[int64]rotator.Scraped{}, holds: map[string]string{}},
		q:  &fakeQueue{dls: map[int64]store.StoredDownload{}, levels: map[int64]rescue.Level{}}, jobs: &fakeJobs{on: map[string]bool{}}}
	e.k = &fakeKinds{q: e.q, now: &e.now, unit: rescue.Unit{Kind: domain.KindMovie, MovieID: 1},
		grabErr: map[string]error{}}
	e.open()
	return e
}

// open (re)opens the store and builds a fresh service over it: a restart.
func (e *env) open() {
	if e.st != nil {
		_ = e.st.Close()
	}
	st, err := store.Open(context.Background(), e.dir)
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { _ = st.Close() })
	e.st = st
	e.svc = New(Deps{Store: st.Priorities(), Mover: e.mv, Queue: e.q, Kinds: e.k, Jobs: e.jobs, Pub: e.rec,
		Modes: func(domain.MediaKind) domain.KindMode { return e.mode }, Max: func() int { return e.max },
		Now: func() time.Time { return e.now }, Log: slog.New(slog.NewTextHandler(&e.logs, nil))})
	if err := e.svc.Start(context.Background()); err != nil {
		e.t.Fatal(err)
	}
}

// running makes the client run a download with seeders connected.
func (e *env) running(id int64, seeders int, done int64) {
	e.mv.seen[id] = rotator.Seen{Found: true, Live: rotation.Live{Size: 100 * mib, Downloaded: done, Seeders: seeders, Running: true}}
}

// minutes runs the watch n times, a minute apart, the client adding perMin
// bytes to every running download.
func (e *env) minutes(n int, perMin int64) {
	e.t.Helper()
	for range n {
		e.now = e.now.Add(time.Minute)
		for id, s := range e.mv.seen {
			if s.Live.Running {
				s.Live.Downloaded += perMin
				e.mv.seen[id] = s
			}
		}
		if err := e.svc.Tick(context.Background()); err != nil {
			e.t.Fatal(err)
		}
	}
}

func (e *env) prioritise(id int64) View {
	e.t.Helper()
	v, err := e.svc.Prioritise(context.Background(), id, "chatbot:phone")
	if err != nil {
		e.t.Fatal(err)
	}
	return v
}

func (e *env) priority(id int64) rescue.Priority {
	e.t.Helper()
	e.svc.mu.Lock()
	defer e.svc.mu.Unlock()
	p, err := e.svc.find(id)
	if err != nil {
		e.t.Fatalf("no priority %d: %v (have %v)", id, err, maps.Keys(e.svc.prios))
	}
	return p
}

func (e *env) events(t domain.EventType) []domain.PriorityEventData {
	var out []domain.PriorityEventData
	for _, ev := range e.rec.Of(t) {
		out = append(out, ev.Data.(domain.PriorityEventData))
	}
	return out
}

// decided is a release found for Dune: accepted when no reason.
func decided(id string, res, seeders int, reasons ...domain.Reason) automation.Decided {
	return automation.Decided{Release: domain.Release{ID: id, Title: "Dune.Part.Two." + id, Seeders: seeders, InfoHash: id + "hash",
		Indexers: []domain.IndexerRef{{Key: "ixa"}}, PublishedAt: t0.Add(-48 * time.Hour)},
		Decision: domain.Decision{ReleaseID: id, ItemRefs: []domain.ItemRef{dune}, Accepted: len(reasons) == 0, Reasons: reasons,
			Resolution: res, Quality: fmt.Sprintf("WEBDL-%dp", res), RankKey: id, Override: domain.OverrideFor(reasons)}}
}

// starve prioritises download 1 (2160p, 0 seeders) and starves it.
func (e *env) starve() {
	e.t.Helper()
	e.q.add(1, "Dune.Part.Two.2160p.old", l2160, dune)
	e.running(1, 0, 0)
	e.prioritise(1)
	e.minutes(10, 0)
}

// rotation0 is a download the client lists but does not run.
func rotation0() rotation.Live { return rotation.Live{Size: 100 * mib} }

func rescueSearchAt(at time.Time, item string) store.RescueSearch {
	return store.RescueSearch{At: at, Priority: 99, Item: item}
}
