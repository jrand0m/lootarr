// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/diskcall"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/events"
	"github.com/jrand0m/lootarr/internal/health"
	"github.com/jrand0m/lootarr/internal/importer"
	"github.com/jrand0m/lootarr/internal/instances"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/rules"
	"github.com/jrand0m/lootarr/internal/scheduler"
	"github.com/jrand0m/lootarr/internal/storage"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/testkit"
)

// torrents is a download client that keeps its torrents and what it was told.
type torrents struct {
	everything
	mu      sync.Mutex
	list    []plugin.Snapshot
	saves   []string
	told    []string
	asked   int
	offline bool
}

func (c *torrents) Setup(context.Context) (plugin.ClientSetup, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.asked++
	if c.offline {
		return plugin.ClientSetup{}, errors.New("client offline")
	}
	return plugin.ClientSetup{SavePaths: c.saves}, nil
}

func (c *torrents) List(context.Context, []string) ([]plugin.Snapshot, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.offline {
		return nil, errors.New("client offline")
	}
	return slices.Clone(c.list), nil
}

func (c *torrents) set(what, id string, paused bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.offline {
		return errors.New("client offline")
	}
	c.told = append(c.told, what+" "+id)
	for i := range c.list {
		if c.list[i].DownloadID == id {
			c.list[i].Paused = paused
		}
	}
	return nil
}

func (c *torrents) Pause(_ context.Context, id string) error  { return c.set("pause", id, true) }
func (c *torrents) Resume(_ context.Context, id string) error { return c.set("resume", id, false) }

func (c *torrents) orders() []string { c.mu.Lock(); defer c.mu.Unlock(); return slices.Clone(c.told) }

func (c *torrents) setOffline(on bool) { c.mu.Lock(); defer c.mu.Unlock(); c.offline = on }

// outageRig runs the app over folders whose mounts the test controls.
type outageRig struct {
	t      *testing.T
	st     *store.Store
	client *torrents
	cfg    *config.Config
	health *health.Registry
	movies string
	tv     string

	mu   sync.Mutex
	now  time.Time
	gone map[string]error // by folder; errHang never answers
	free chan struct{}
	seen []domain.EventType
}

var errHang = errors.New("hang")

func newOutageRig(t *testing.T) *outageRig {
	r := &outageRig{t: t, st: testkit.Store(t), now: time.Now(), gone: map[string]error{}, free: make(chan struct{}),
		movies: t.TempDir(), tv: t.TempDir()}
	t.Cleanup(func() { close(r.free) })
	r.cfg = testConfig(r.movies)
	r.cfg.RootFolders[1].Path = r.tv
	r.cfg.Import.WaitForStorage = true
	r.client = &torrents{saves: []string{filepath.Join(r.movies, ".dl"), filepath.Join(r.tv, ".dl")}}
	return r
}

func (r *outageRig) read(path string, _ []string) storage.Reading {
	r.mu.Lock()
	err := r.gone[path]
	for folder, e := range r.gone {
		if storage.Within(folder, path) {
			err = e
		}
	}
	r.mu.Unlock()
	if errors.Is(err, errHang) {
		<-r.free
	}
	return storage.Reading{Err: err, Mount: "/"}
}

func (r *outageRig) take(folder string, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.gone[folder] = err; err == nil {
		delete(r.gone, folder)
	}
}

func (r *outageRig) pass(d time.Duration) { r.mu.Lock(); defer r.mu.Unlock(); r.now = r.now.Add(d) }

func (r *outageRig) clock() time.Time { r.mu.Lock(); defer r.mu.Unlock(); return r.now }

// start runs the app; stop ends it, as a restart does.
func (r *outageRig) start() (a *App, stop func()) {
	r.t.Helper()
	reg := plugin.NewRegistry()
	for _, k := range []plugin.Kind{plugin.KindIndexer, plugin.KindDownloader, plugin.KindMetadata, plugin.KindMediaServer, plugin.KindNotifier} {
		reg.MustRegister(plugin.Registration{Manifest: plugin.Manifest{ID: "x" + string(k), Kind: k, APIVersion: plugin.APIVersion},
			New: func(plugin.Instance) (any, error) {
				if k == plugin.KindDownloader {
					return r.client, nil
				}
				return everything{}, nil
			}})
	}
	ctx, cancel := context.WithCancel(context.Background())
	bus := events.New()
	sub := bus.Subscribe(64, func(t domain.EventType) bool { return t == domain.EvStorageAway || t == domain.EvStorageBack })
	go func() {
		for ev, err := sub.Next(ctx); err == nil; ev, err = sub.Next(ctx) {
			r.mu.Lock()
			r.seen = append(r.seen, ev.Type)
			r.mu.Unlock()
		}
	}()
	r.health = health.New(bus, nil, nil)
	jobs := scheduler.New(scheduler.Options{})
	a, err := New(ctx, Deps{Config: func() *config.Config { return r.cfg }, Store: r.st, Bus: bus, Health: r.health, Jobs: jobs, HTTP: httpFor{},
		Plugins: reg, UIClients: func() int { return 0 }, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Options: Options{DiskCalls: diskcall.New(20 * time.Millisecond), ReadFolder: r.read, StorageNow: r.clock, CloseLimit: time.Second}})
	if err != nil {
		r.t.Fatal(err)
	}
	jobs.Start(ctx)
	began := time.Now()
	if err := a.Start(ctx); err != nil {
		r.t.Fatal(err)
	}
	if took := time.Since(began); took > 3*time.Second {
		r.t.Fatalf("the start waited %v for the storage", took)
	}
	return a, func() {
		cancel()
		a.Close()
		_ = jobs.Stop(context.Background())
		sub.Close()
		bus.Close()
	}
}

func (r *outageRig) check(a *App) {
	r.t.Helper()
	if err := a.Storage.Check(context.Background()); err != nil {
		r.t.Fatal(err)
	}
}

// download puts a torrent in the client and, for a kind, in lootarr's queue.
func (r *outageRig) download(id, saved string, kind domain.MediaKind, state domain.DownloadState, paused bool) int64 {
	r.t.Helper()
	r.client.list = append(r.client.list, plugin.Snapshot{DownloadID: id, Name: id, Category: "lootarr-" + string(kind), State: domain.StateDownloading,
		SavePath: saved, ContentPath: filepath.Join(saved, id), Paused: paused, Seeders: 1})
	if kind == "" {
		return 0
	}
	ctx := context.Background()
	_, d, err := r.st.Queue().CreateGrab(ctx, domain.Grab{Kind: kind, Release: domain.Release{Title: id}, Downloader: "a", SentAt: time.Now()},
		domain.Download{Downloader: "a", DownloadID: id, Title: id, Kind: kind, Protocol: domain.ProtoTorrent, State: state,
			Category: "lootarr-" + string(kind), AddedAt: time.Now()})
	if err == nil {
		d.SavePath, d.ContentPath = saved, filepath.Join(saved, id)
		err = r.st.Queue().Save(ctx, d)
	}
	if err != nil {
		r.t.Fatal(err)
	}
	return d.ID
}

func (r *outageRig) state(id int64) store.StoredDownload {
	r.t.Helper()
	d, ok, err := r.st.Queue().Download(context.Background(), id)
	if err != nil || !ok {
		r.t.Fatal(ok, err)
	}
	return d
}

func (r *outageRig) told(want ...string) {
	r.t.Helper()
	if got := r.client.orders(); !slices.Equal(got, want) {
		r.t.Fatalf("the client was told %v, want %v", got, want)
	}
}

// An outage of the movie disk from a start with storage that never answers,
// over a restart, to its return.
func TestAnOutageFromStartToReturn(t *testing.T) {
	r := newOutageRig(t)
	moviesDL, tvDL := r.client.saves[0], r.client.saves[1]
	r.download("film", moviesDL, domain.KindMovie, domain.StateDownloading, false)
	r.download("stopped-by-user", moviesDL, domain.KindMovie, domain.StateDownloading, true)
	r.download("episode", tvDL, domain.KindTV, domain.StateDownloading, false)
	done := r.download("finished", moviesDL, domain.KindMovie, domain.StateCompleted, false)
	r.take(r.movies, errHang)

	a, stop := r.start()
	if err := a.away(domain.KindMovie); !errors.Is(err, domain.ErrStorageAway) {
		t.Fatalf("the gate is closed from the first look: %v", err)
	}
	if err := a.away(domain.KindTV); err != nil {
		t.Fatal(err)
	}
	a.Importer.Enqueue(context.Background(), done)
	r.pass(storage.CheckEvery)
	r.check(a)
	r.told("pause film", "pause finished")
	h, ok := r.health.Get(storage.Ref)
	if !ok || h.Status == domain.HealthOK || !strings.Contains(h.LastErrorMessage, r.movies+" does not answer") {
		t.Fatalf("%+v", h)
	}
	a.Importer.Wait()
	if d := r.state(done); d.State != domain.StateCompleted {
		t.Fatalf("the import waits, not %s", d.State)
	}
	stop()

	r.take(r.movies, fs.ErrNotExist)
	a, stop = r.start()
	r.check(a)
	r.told("pause film", "pause finished")
	r.take(r.movies, nil)
	r.check(a)
	r.pass(storage.HoldOff - time.Second)
	r.check(a)
	r.told("pause film", "pause finished") // back, but not for long enough
	r.client.setOffline(true)
	r.pass(time.Second)
	r.check(a)
	r.told("pause film", "pause finished") // it cannot be reached yet
	r.client.setOffline(false)
	r.check(a)
	r.told("pause film", "pause finished", "resume film", "resume finished")
	testkit.Eventually(t, 5*time.Second, "the waiting import runs", func() bool { return r.state(done).State != domain.StateCompleted })
	if h, _ := r.health.Get(storage.Ref); h.Status != domain.HealthOK {
		t.Fatalf("%+v", h)
	}
	testkit.Eventually(t, 5*time.Second, "one event each way", func() bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		return slices.Equal(r.seen, []domain.EventType{domain.EvStorageAway, domain.EvStorageBack})
	})
	stop()
}

func TestTurningTheWaitOffResumesTheDownloads(t *testing.T) {
	r := newOutageRig(t)
	r.download("film", r.client.saves[0], domain.KindMovie, domain.StateDownloading, false)
	r.take(r.movies, fs.ErrNotExist)
	if _, err := r.st.Library().SaveFile(context.Background(), domain.LibraryFile{Item: domain.ItemRef{Kind: domain.KindMovie, ID: 1},
		Path: filepath.Join(r.movies, "a.mkv"), AddedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	a, stop := r.start()
	defer stop()
	r.pass(storage.CheckEvery)
	r.check(a)
	r.told("pause film")
	next := *r.cfg
	next.Import.WaitForStorage = false
	r.cfg = &next
	r.check(a)
	r.told("pause film", "resume film")
	if err := a.away(domain.KindMovie); err != nil {
		t.Fatal(err)
	}
}

func TestTheFoldersThatAreNeeded(t *testing.T) {
	ctx := context.Background()
	r := newOutageRig(t)
	r.cfg.Federation.Enabled, r.cfg.Federation.Transfers.StagingDir = false, "/staging"
	a, stop := r.start()
	defer stop()
	has := func(n storage.Need) bool {
		return slices.Contains(a.neededFolders(ctx), n)
	}
	if !has(storage.Need{Path: r.movies, Kind: domain.KindMovie}) || !has(storage.Need{Path: r.client.saves[0], Client: "a"}) {
		t.Fatalf("%+v", a.neededFolders(ctx))
	}
	if has(storage.Need{Path: "/staging"}) {
		t.Fatal("no federation, no staging folder")
	}
	r.cfg.Federation.Enabled = true
	if !has(storage.Need{Path: "/staging"}) {
		t.Fatal("staging folder")
	}
	r.cfg.MediaKinds = map[domain.MediaKind]domain.KindMode{domain.KindTV: domain.ModeDisabled}
	if has(storage.Need{Path: r.tv, Kind: domain.KindTV}) {
		t.Fatal("a disabled kind needs no folder")
	}
}

func TestAClientIsAskedNowAndThenWhereItSaves(t *testing.T) {
	ctx := context.Background()
	r := newOutageRig(t)
	a, stop := r.start()
	defer stop()
	s := &saveFolders{}
	ask := func() []storage.Need {
		return s.needs(ctx, instances.Of[plugin.Downloader](a.Instances, plugin.KindDownloader)[0], nil)
	}
	unread := []storage.Need{{Client: "a", Unread: true}}
	if got := ask(); !slices.Equal(got, unread) {
		t.Fatalf("before the start is over nobody is asked: %+v", got)
	}
	s.open()
	before := r.client.askedTimes()
	ask()
	if got := ask(); len(got) != 2 || got[0].Path != r.client.saves[0] || r.client.askedTimes() != before+1 {
		t.Fatalf("%+v after %d", got, r.client.askedTimes()-before)
	}
	s.keep("a", savedTo{paths: []string{"/old"}, at: time.Now().Add(-setupEvery)})
	r.client.setOffline(true)
	if got := ask(); len(got) != 1 || got[0].Path != "/old" {
		t.Fatalf("a client that cannot be read keeps its folders: %+v", got)
	}
	s.open()
	if got := ask(); !slices.Equal(got, unread) {
		t.Fatalf("%+v", got)
	}
}

func (c *torrents) askedTimes() int { c.mu.Lock(); defer c.mu.Unlock(); return c.asked }

func TestAClientThatCannotTellSavesWhereItsDownloadsAre(t *testing.T) {
	live := []store.StoredDownload{{}, {}, {}, {}}
	for i, d := range []domain.Download{{Downloader: "a", SavePath: "/x"}, {Downloader: "a", SavePath: "/x"}, {Downloader: "b", SavePath: "/y"}, {Downloader: "a"}} {
		live[i].Download = d
	}
	if got := savePathsOf("a", live); !slices.Equal(got, []string{"/x"}) {
		t.Fatal(got)
	}
}

func TestOnlyImportsThatWaitedForStorageRunAgain(t *testing.T) {
	r := newOutageRig(t)
	a, stop := r.start()
	defer stop()
	waited := r.download("waited", r.client.saves[0], domain.KindMovie, domain.StateImportBlocked, false)
	other := r.download("other", r.client.saves[0], domain.KindMovie, domain.StateImportBlocked, false)
	for id, reason := range map[int64]string{waited: importer.ReasonStorage, other: "no-match"} {
		d := r.state(id)
		d.StatusReason = reason
		if err := r.st.Queue().Save(context.Background(), d); err != nil {
			t.Fatal(err)
		}
	}
	a.storageReturned(context.Background())
	a.Importer.Wait()
	if d := r.state(waited); d.StatusReason == importer.ReasonStorage {
		t.Fatalf("%+v", d.Download)
	}
	if d := r.state(other); d.StatusReason != "no-match" {
		t.Fatalf("%+v", d.Download)
	}
}

func TestTheAppClosesAlthoughWorkHangs(t *testing.T) {
	a, stop := newOutageRig(t).start()
	defer stop()
	stuck := make(chan struct{})
	defer close(stuck)
	a.d.Options.CloseLimit = 20 * time.Millisecond
	a.goRun(func() { <-stuck })
	closed := make(chan struct{})
	go func() { a.Close(); close(closed) }()
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("the shutdown waits for a dead mount")
	}
}

func TestOptionsHaveDefaults(t *testing.T) {
	if o := (Options{}).filled(); o.CloseLimit != 10*time.Second || o.TestInterval != 10*time.Minute || o.PurgeMode != rules.ModeDryRun {
		t.Fatalf("%+v", o)
	}
	if o := (Options{CloseLimit: time.Second, TestInterval: time.Second, PurgeMode: rules.ModeLive}).filled(); o.CloseLimit != time.Second ||
		o.TestInterval != time.Second || o.PurgeMode != rules.ModeLive {
		t.Fatalf("%+v", o)
	}
}

func TestDownloadsShowThatASaveFolderIsTheRightOne(t *testing.T) {
	r := newOutageRig(t)
	for _, id := range []string{"a", "b", "c", "d", "e", "f"} {
		r.download(id, r.movies, domain.KindMovie, domain.StateDownloading, false)
	}
	r.download("elsewhere", r.tv, domain.KindTV, domain.StateDownloading, false)
	a, stop := r.start()
	defer stop()
	if got, expected := a.folderSamples(context.Background(), storage.Need{Path: r.movies, Client: "a"}); len(got) != sampleFiles || expected {
		t.Fatal(got, expected)
	}
	got, expected := a.folderSamples(context.Background(), storage.Need{Path: r.tv, Client: "a"})
	if len(got) != 1 || got[0] != filepath.Join(r.tv, "elsewhere") || expected {
		t.Fatal(got, expected)
	}
}

func TestDownloadsOnHoldAreNotTheWatchs(t *testing.T) {
	r := newOutageRig(t)
	r.download("Mine", r.movies, domain.KindMovie, domain.StateDownloading, false)
	r.download("done", r.movies, domain.KindMovie, domain.StateImported, false)
	r.download("", r.movies, domain.KindMovie, domain.StateQueued, false)
	held := r.state(r.download("held", r.movies, domain.KindMovie, domain.StateDownloading, false))
	held.Category = domain.HoldCategory
	if err := r.st.Queue().Save(context.Background(), held); err != nil {
		t.Fatal(err)
	}
	a, stop := r.start()
	defer stop()
	own, err := a.ownDownloads(context.Background())
	if err != nil || len(own) != 1 || len(own["a"]) != 2 || !own["a"]["mine"].Unfinished || own["a"]["done"].Unfinished || own["a"]["done"].Kind != domain.KindMovie {
		t.Fatalf("%+v %v", own, err)
	}
}

func TestARootFolderThatIsWaitedForIsNotRead(t *testing.T) {
	r := newOutageRig(t)
	if err := os.WriteFile(filepath.Join(r.movies, "film.mkv"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	a, stop := r.start()
	defer stop()
	r.check(a)
	if err := a.probeRoot(r.movies); err != nil {
		t.Fatal(err)
	}
	r.take(r.movies, fs.ErrNotExist)
	r.check(a)
	if err := a.probeRoot(r.movies); !errors.Is(err, domain.ErrStorageAway) {
		t.Fatal(err)
	}
}
