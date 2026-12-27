// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package storage waits for storage that is away: an unmounted disk, a dead
// network mount, a folder that answers with errors. It watches every folder
// lootarr and its download clients write to, tells the other modules when to
// wait, pauses the downloads that would write to a lost folder and resumes
// exactly those once the folder has been back for a while.
package storage

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jrand0m/lootarr/internal/diskcall"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/health"
	"github.com/jrand0m/lootarr/internal/logx"
	"github.com/jrand0m/lootarr/internal/plugin"
)

// Job is the scheduled check.
const Job = "storage.watch"

// Ref is the health item of all storage.
var Ref = domain.IntegrationRef{Type: domain.StorageHealthType, Key: "folders"}

// Need is a folder lootarr needs, and for what: a media kind's library, a
// download client's save folder, or neither (peer transfers).
type Need struct {
	Path   string
	Kind   domain.MediaKind
	Client domain.ObjectKey
	// Unread: the client could not say where it saves now; the folders
	// remembered for it stay watched.
	Unread bool
}

// Own is what lootarr knows about a download it sent to a client.
type Own struct {
	Kind       domain.MediaKind
	Unfinished bool
}

// Client is a running download client.
type Client struct {
	Key  domain.ObjectKey
	Impl plugin.Downloader
}

// Repo persists the watch (store.Storage).
type Repo interface {
	Folders(ctx context.Context) ([]Folder, error)
	SaveFolder(ctx context.Context, f Folder) error
	DeleteFolder(ctx context.Context, path string) error
	Paused(ctx context.Context) ([]Paused, error)
	SavePaused(ctx context.Context, p Paused) error
	DeletePaused(ctx context.Context, client domain.ObjectKey, id string) error
	Outage(ctx context.Context) (time.Time, error)
	SetOutage(ctx context.Context, since time.Time) error // zero: none
}

// Reporter records health (health.Registry).
type Reporter interface {
	Report(ref domain.IntegrationRef, o health.Observation) domain.IntegrationHealth
	Get(ref domain.IntegrationRef) (domain.IntegrationHealth, bool)
}

// Publisher is the event bus.
type Publisher interface {
	Publish(domain.Event) (domain.Event, error)
}

// Deps wires the watch.
type Deps struct {
	Repo   Repo
	Health Reporter
	Pub    Publisher
	// Needs lists the folders to watch; none switches waiting off.
	Needs func(ctx context.Context) []Need
	// Samples names a few files that must be in the folder: a library's
	// files on record (expected), or files that merely may be there.
	Samples func(ctx context.Context, n Need) (files []string, expected bool)
	Clients func() []Client
	// Own maps the downloads lootarr sent, by client and lower-case id;
	// ones on hold are left out.
	Own    func(ctx context.Context) (map[domain.ObjectKey]map[string]Own, error)
	Active func(domain.MediaKind) bool
	// Returned runs after a lost folder is back for good.
	Returned func(ctx context.Context)
	Calls    *diskcall.Calls                             // default diskcall.Shared
	Read     func(path string, samples []string) Reading // default Read
	Now      func() time.Time
	Log      *slog.Logger
}

// watched is a folder with who needs it now.
type watched struct {
	Folder
	need   Need
	kinds  []domain.MediaKind
	shared bool // clients save there for every kind
}

func (w watched) serves(k domain.MediaKind) bool { return w.shared || slices.Contains(w.kinds, k) }

// Watch is the storage watch: the one writer of its records.
type Watch struct {
	d       Deps
	checkMu sync.Mutex // one full check at a time

	outage  time.Time                   // under checkMu: when the outage the user was told about began
	failing map[domain.ObjectKey]string // under checkMu: the last trouble with a client, logged once

	mu      sync.RWMutex // guards the fields below
	folders map[string]watched
	paused  map[domain.ObjectKey]map[string]Paused
}

// New loads what the last run remembered.
func New(ctx context.Context, d Deps) (*Watch, error) {
	if d.Calls == nil {
		d.Calls = diskcall.Shared
	}
	if d.Read == nil {
		d.Read = Read
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	w := &Watch{d: d, folders: map[string]watched{}, paused: map[domain.ObjectKey]map[string]Paused{},
		failing: map[domain.ObjectKey]string{}}
	folders, err1 := d.Repo.Folders(ctx)
	paused, err2 := d.Repo.Paused(ctx)
	outage, err3 := d.Repo.Outage(ctx)
	for _, f := range folders {
		w.folders[f.Path] = watched{Folder: f.Restarted()}
	}
	for _, p := range paused {
		w.keep(p)
	}
	w.outage = outage
	return w, errors.Join(err1, err2, err3)
}

func (w *Watch) warn(msg string, err error, args ...any) { logx.WarnIf(w.d.Log, msg, err, args...) }

// Check looks at every needed folder, tells the user about a loss or a
// return, and pauses and resumes the downloads concerned.
func (w *Watch) Check(ctx context.Context) error {
	w.checkMu.Lock()
	defer w.checkMu.Unlock()
	w.setNeeds(ctx, w.d.Needs(ctx))
	back := w.look(ctx, ctx, nil)
	w.pauses(ctx)
	w.tell(ctx)
	if back && w.d.Returned != nil {
		w.d.Returned(ctx)
	}
	return ctx.Err()
}

// Begin is the first look at the start of lootarr: it waits for the storage
// for at most limit, asks no download client and tells nobody; the first
// Check does the rest.
func (w *Watch) Begin(ctx context.Context, limit time.Duration) {
	w.checkMu.Lock()
	defer w.checkMu.Unlock()
	w.setNeeds(ctx, w.d.Needs(ctx))
	probing, done := context.WithTimeout(ctx, limit)
	defer done()
	w.look(ctx, probing, nil)
}

// setNeeds takes over what is needed now; a folder nobody needs is forgotten.
func (w *Watch) setNeeds(ctx context.Context, needs []Need) {
	w.mu.Lock()
	defer w.mu.Unlock()
	next := map[string]watched{}
	for _, n := range append(slices.Clone(needs), w.remembered(needs)...) {
		if n.Path != "" {
			next[n.Path] = w.join(next, n)
		}
	}
	for path, f := range next {
		slices.Sort(f.Clients)
		next[path] = placed(f, next)
		if old, known := w.folders[path]; known {
			w.record(ctx, old.Folder, f.Folder)
		}
	}
	for path := range w.folders {
		if _, ok := next[path]; !ok {
			w.warn("forget a storage folder", w.d.Repo.DeleteFolder(ctx, path), "folder", path)
		}
	}
	w.folders = next
}

// remembered are the known save folders of the clients that cannot be read.
func (w *Watch) remembered(needs []Need) []Need {
	var out []Need
	for _, n := range needs {
		for path, f := range w.folders {
			if n.Unread && slices.Contains(f.Clients, n.Client) {
				out = append(out, Need{Path: path, Client: n.Client})
			}
		}
	}
	return out
}

// join adds one need to its folder.
func (w *Watch) join(next map[string]watched, n Need) watched {
	f, ok := next[n.Path]
	if !ok {
		f = watched{Folder: w.folders[n.Path].Folder, need: n}
		f.Path, f.Clients = n.Path, nil
	}
	if n.Kind != "" {
		f.need, f.kinds = n, append(f.kinds, n.Kind)
	}
	if n.Client != "" && !slices.Contains(f.Clients, n.Client) {
		f.Clients = append(f.Clients, n.Client)
	}
	return f
}

// placed says whom a save folder serves: the kinds of the libraries it lies
// in, or every kind when it lies in none.
func placed(f watched, all map[string]watched) watched {
	if len(f.Clients) == 0 || len(f.kinds) > 0 {
		return f
	}
	for path, lib := range all {
		if lib.need.Kind != "" && Within(path, f.Path) {
			f.kinds = append(f.kinds, lib.need.Kind)
		}
	}
	f.shared = len(f.kinds) == 0
	return f
}

// look probes the watched folders that pick (nil: all) names, side by side,
// and moves each on; it reports whether a lost one is back for good. It
// waits for answers until probing ends.
func (w *Watch) look(ctx, probing context.Context, pick func(watched) bool) (back bool) {
	var wg sync.WaitGroup
	var backMu sync.Mutex
	for _, f := range w.list() {
		if pick != nil && !pick(f) {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			if w.move(ctx, probing, f) {
				backMu.Lock()
				back = true
				backMu.Unlock()
			}
		}()
	}
	wg.Wait()
	return back
}

func (w *Watch) list() []watched {
	w.mu.RLock()
	defer w.mu.RUnlock()
	out := make([]watched, 0, len(w.folders))
	for _, f := range w.folders {
		out = append(out, f)
	}
	slices.SortFunc(out, func(a, b watched) int { return strings.Compare(a.Path, b.Path) })
	return out
}

// move probes one folder and records what it means.
func (w *Watch) move(ctx, probing context.Context, f watched) (back bool) {
	samples, expected := w.d.Samples(ctx, f.need)
	r, err := diskcall.Ask(probing, w.d.Calls, f.Path, func() Reading { return w.d.Read(f.Path, samples) })
	switch {
	case errors.Is(err, context.Canceled):
		return false // shutting down: nothing was learnt
	case err != nil:
		r = Reading{Err: diskcall.ErrNoAnswer}
	}
	want := 0
	if expected {
		want = len(samples)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	cur, ok := w.folders[f.Path]
	if !ok {
		return false // no longer needed
	}
	was := cur.Folder
	what, reason := Judge(was, r, want)
	cur.Folder = Next(was, what, reason, w.d.Now().UTC())
	if what == Good && r.Mount != "" {
		cur.Mount = r.Mount
	}
	w.folders[f.Path] = cur
	w.record(ctx, was, cur.Folder)
	return was.Lost() && cur.Phase == Ready
}

// record saves and logs a folder that changed.
func (w *Watch) record(ctx context.Context, was, now Folder) {
	if was.Phase == now.Phase && was.Reason == now.Reason && was.Mount == now.Mount && slices.Equal(was.Clients, now.Clients) {
		return
	}
	w.warn("save a storage folder", w.d.Repo.SaveFolder(ctx, now), "folder", now.Path)
	if was.Phase != now.Phase && (was.Waiting() || now.Waiting()) {
		w.d.Log.Info("storage folder changed", "folder", now.Path, "from", was.Phase, "to", now.Phase, "reason", now.Reason)
	}
}

// Away answers from the last check whether the storage of a kind's library
// and of the paths is there; it is a domain.Storage.
func (w *Watch) Away(kind domain.MediaKind, paths ...string) error {
	return awayError(w.waiting(kind, paths))
}

// Confirm is Away after a fresh look at the folders concerned: ask it when
// something just failed that a lost folder would explain. A folder known to
// be lost is not looked at: only Check ends an outage.
func (w *Watch) Confirm(ctx context.Context, kind domain.MediaKind, paths ...string) error {
	w.look(ctx, ctx, func(f watched) bool { return !f.Lost() && f.concerns(kind, paths) })
	return w.Away(kind, paths...)
}

// ReturnedAt is when the storage of a kind and the paths was last back from
// an outage; times before it say nothing about a download.
func (w *Watch) ReturnedAt(kind domain.MediaKind, paths ...string) time.Time {
	var last time.Time
	for _, f := range w.list() {
		if f.concerns(kind, paths) && f.ReturnedAt.After(last) {
			last = f.ReturnedAt
		}
	}
	return last
}

func (w watched) concerns(kind domain.MediaKind, paths []string) bool {
	return kind != "" && w.serves(kind) || slices.ContainsFunc(paths, func(p string) bool { return p != "" && Within(w.Path, p) })
}

func (w *Watch) waiting(kind domain.MediaKind, paths []string) []domain.AwayFolder {
	var out []domain.AwayFolder
	for _, f := range w.list() {
		if f.Waiting() && f.concerns(kind, paths) {
			out = append(out, f.describe())
		}
	}
	return out
}

func awayError(folders []domain.AwayFolder) error {
	if len(folders) == 0 {
		return nil
	}
	return domain.StorageAwayError{Folders: folders}
}

func (w watched) describe() domain.AwayFolder {
	if w.Phase == Returning {
		return domain.AwayFolder{Path: w.Path, Reason: "is back and must stay for a while first"}
	}
	return domain.AwayFolder{Path: w.Path, Reason: w.Reason}
}

// tell keeps the health item current and publishes one event when storage
// is lost and one when all of it is back.
func (w *Watch) tell(ctx context.Context) {
	var lost []domain.AwayFolder
	for _, f := range w.list() {
		if f.Lost() {
			lost = append(lost, f.describe())
		}
	}
	w.report(lost)
	began := w.outage
	switch {
	case len(lost) > 0 && began.IsZero():
		w.setOutage(ctx, w.d.Now().UTC())
		w.publish(domain.EvStorageAway, lost)
	case len(lost) == 0 && !began.IsZero():
		w.setOutage(ctx, time.Time{})
		w.publish(domain.EvStorageBack, nil)
	}
}

func (w *Watch) setOutage(ctx context.Context, since time.Time) {
	w.outage = since
	w.warn("save the storage outage", w.d.Repo.SetOutage(ctx, since))
}

func (w *Watch) publish(t domain.EventType, folders []domain.AwayFolder) {
	_, err := w.d.Pub.Publish(domain.Event{Type: t, Actor: "system", Data: domain.StorageEventData{Folders: folders}})
	w.warn("publish a storage event", err)
}

// report writes the health item when its text changed; storage that was
// always there has none.
func (w *Watch) report(lost []domain.AwayFolder) {
	msg := message(lost, w.pausedCount())
	if h, _ := w.d.Health.Get(Ref); h.LastErrorMessage == msg {
		return
	}
	o := health.Observation{OK: true}
	if msg != "" {
		o = health.Observation{Class: health.ClassStorage, Message: msg}
	}
	w.d.Health.Report(Ref, o)
}

func message(lost []domain.AwayFolder, paused int) string {
	if len(lost) == 0 {
		return ""
	}
	s := domain.FolderList(lost) + ". Imports, searches and transfers there wait"
	switch paused {
	case 0:
	case 1:
		s += "; 1 download is paused"
	default:
		s += "; " + strconv.Itoa(paused) + " downloads are paused"
	}
	return s
}
