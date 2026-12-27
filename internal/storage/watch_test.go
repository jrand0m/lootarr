// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package storage_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/diskcall"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/health"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/storage"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/testkit"
)

var gone = storage.Reading{Err: &fs.PathError{Op: "stat", Path: "x", Err: fs.ErrNotExist}}

func fine(mount string) storage.Reading { return storage.Reading{Mount: mount} }

// client is a download client in memory.
type client struct {
	plugin.Downloader
	mu       sync.Mutex
	list     []plugin.Snapshot
	down     error // unreachable
	calls    []string
	lists    int             // times it was asked for its downloads
	sticky   map[string]bool // stops again after every resume
	protocol domain.Protocol
}

func (c *client) Protocols() []domain.Protocol { return []domain.Protocol{c.protocol} }

func (c *client) List(context.Context, []string) ([]plugin.Snapshot, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lists++
	return slices.Clone(c.list), c.down
}

func (c *client) Pause(_ context.Context, id string) error  { return c.set("pause", id, true) }
func (c *client) Resume(_ context.Context, id string) error { return c.set("resume", id, false) }

func (c *client) set(what, id string, paused bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.down != nil {
		return c.down
	}
	c.calls = append(c.calls, what+" "+id)
	for i := range c.list {
		if strings.EqualFold(c.list[i].DownloadID, id) {
			c.list[i].Paused = paused || c.sticky[id]
		}
	}
	return nil
}

func (c *client) took() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := c.calls
	c.calls = nil
	slices.Sort(out)
	return out
}

// counted counts the folder records written.
type counted struct {
	storage.Repo
	saves *int
}

func (c counted) SaveFolder(ctx context.Context, f storage.Folder) error {
	*c.saves++
	return c.Repo.SaveFolder(ctx, f)
}

type world struct {
	t        *testing.T
	st       *store.Store
	pub      *testkit.Recorder
	health   *health.Registry
	mu       sync.Mutex
	disk     map[string]storage.Reading
	hang     map[string]chan struct{}
	reads    map[string]int
	expected map[string]int
	needs    []storage.Need
	saves    int // folder records written
	clients  []storage.Client
	own      map[domain.ObjectKey]map[string]storage.Own
	ownErr   error
	inactive map[domain.MediaKind]bool
	now      time.Time
	returned int
	limit    time.Duration
	logs     bytes.Buffer
	w        *storage.Watch
}

func newWorld(t *testing.T) *world {
	h := &world{t: t, st: testkit.Store(t), pub: &testkit.Recorder{}, now: time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC),
		disk: map[string]storage.Reading{}, hang: map[string]chan struct{}{}, reads: map[string]int{}, expected: map[string]int{},
		inactive: map[domain.MediaKind]bool{}, limit: 5 * time.Second}
	h.health = health.New(nil, nil, func() time.Time { return h.now })
	return h
}

func (h *world) need(path string, kind domain.MediaKind, client domain.ObjectKey) *world {
	h.needs = append(h.needs, storage.Need{Path: path, Kind: kind, Client: client})
	if _, ok := h.disk[path]; !ok {
		h.disk[path] = fine(path)
	}
	return h
}

func (h *world) client(key domain.ObjectKey, list ...plugin.Snapshot) *client {
	c := &client{list: list, protocol: domain.ProtoTorrent, sticky: map[string]bool{}}
	h.clients = append(h.clients, storage.Client{Key: key, Impl: c})
	return c
}

func (h *world) set(path string, r storage.Reading) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.disk[path] = r
}

func (h *world) read(path string, samples []string) storage.Reading {
	h.mu.Lock()
	h.reads[path]++
	r, wait := h.disk[path], h.hang[path]
	h.mu.Unlock()
	if wait != nil {
		<-wait
	}
	r.Found = min(r.Found, len(samples))
	return r
}

// start builds the watch on what the database remembers.
func (h *world) start() *world {
	h.t.Helper()
	w, err := storage.New(context.Background(), storage.Deps{Repo: counted{h.st.Storage(), &h.saves}, Health: h.health, Pub: h.pub,
		Needs: func(context.Context) []storage.Need { return h.needs },
		Samples: func(_ context.Context, n storage.Need) ([]string, bool) {
			return make([]string, h.expected[n.Path]), n.Kind != ""
		},
		Clients: func() []storage.Client { return h.clients },
		Own: func(context.Context) (map[domain.ObjectKey]map[string]storage.Own, error) {
			return h.own, h.ownErr
		},
		Active:   func(k domain.MediaKind) bool { return !h.inactive[k] },
		Returned: func(context.Context) { h.returned++ },
		Calls:    diskcall.New(h.limit), Read: h.read, Now: func() time.Time { return h.now },
		Log: slog.New(slog.NewTextHandler(&h.logs, nil))})
	if err != nil {
		h.t.Fatal(err)
	}
	h.w = w
	return h
}

func (h *world) check() {
	h.t.Helper()
	if err := h.w.Check(context.Background()); err != nil {
		h.t.Fatal(err)
	}
}

// after moves the clock and checks.
func (h *world) after(d time.Duration) { h.t.Helper(); h.now = h.now.Add(d); h.check() }

func (h *world) events() string {
	return fmt.Sprintf("%d away %d back", len(h.pub.Of(domain.EvStorageAway)), len(h.pub.Of(domain.EvStorageBack)))
}

func (h *world) wantCalls(c *client, want ...string) {
	h.t.Helper()
	if got := c.took(); !slices.Equal(got, want) {
		h.t.Fatalf("client calls %q, want %q", got, want)
	}
}

func at(id, path string) plugin.Snapshot {
	return plugin.Snapshot{DownloadID: id, Name: "name " + id, SavePath: path}
}

func paused(sn plugin.Snapshot) plugin.Snapshot { sn.Paused = true; return sn }

func TestOnlyWhatRanOnTheLostFolderIsPausedAndResumed(t *testing.T) {
	h := newWorld(t).need("/movies", domain.KindMovie, "").need("/movies/dl", "", "qb").need("/tv", domain.KindTV, "").need("/tv/dl", "", "qb")
	seeded := at("stopped", "/movies/dl")
	seeded.SeedPhase = plugin.SeedStopped
	c := h.client("qb", at("AA", "/movies/dl"), paused(at("user", "/movies/dl")), seeded, at("show", "/tv/dl"), at("else", "/other"))
	h.start().check()
	h.wantCalls(c)
	h.set("/movies", gone)
	h.set("/movies/dl", gone)
	h.after(storage.CheckEvery)
	h.wantCalls(c, "pause AA")
	if !h.w.IsPaused("qb", "aa") || h.w.IsPaused("qb", "user") {
		t.Fatal("the record names exactly what was paused")
	}
	h.after(storage.CheckEvery)
	h.wantCalls(c)
	h.set("/movies", fine("/movies"))
	h.set("/movies/dl", fine("/movies/dl"))
	h.after(time.Hour)
	h.after(storage.HoldOff - time.Second)
	h.wantCalls(c)
	if h.returned != 0 {
		t.Fatal("not back before the hold-off is over")
	}
	h.after(time.Second)
	h.wantCalls(c, "resume aa")
	if h.returned != 1 {
		t.Fatalf("returned %d times", h.returned)
	}
	h.after(storage.CheckEvery)
	h.wantCalls(c)
	if h.w.IsPaused("qb", "aa") {
		t.Fatal("a resumed download is off the list")
	}
}

func TestALostLibraryStopsItsKindOnly(t *testing.T) {
	h := newWorld(t).need("/movies", domain.KindMovie, "").need("/tv", domain.KindTV, "").need("/downloads", "", "qb")
	c := h.client("qb", at("film", "/downloads"), at("done", "/downloads"), at("show", "/downloads"))
	h.own = map[domain.ObjectKey]map[string]storage.Own{"qb": {"film": {Kind: domain.KindMovie, Unfinished: true},
		"done": {Kind: domain.KindMovie}, "show": {Kind: domain.KindTV, Unfinished: true}}}
	h.start().check()
	h.set("/movies", gone)
	h.after(storage.CheckEvery)
	h.wantCalls(c, "pause film")
	if h.w.Away(domain.KindMovie) == nil || h.w.Away(domain.KindTV) != nil || h.w.Away("", "/movies/x") == nil || h.w.Away("", "/downloads/x", "") != nil {
		t.Fatal("the gate closes for movies only")
	}
}

func TestALostSharedFolderStopsEverything(t *testing.T) {
	h := newWorld(t).need("/movies", domain.KindMovie, "").need("/downloads", "", "qb").need("/peers", "", "")
	c := h.client("qb", at("a", "/downloads"), at("b", "/movies/x"))
	h.own = map[domain.ObjectKey]map[string]storage.Own{"qb": {"b": {Kind: domain.KindMovie, Unfinished: true}}}
	h.start().check()
	h.set("/peers", gone)
	h.after(storage.CheckEvery)
	h.wantCalls(c)
	for _, k := range domain.MediaKinds {
		if h.w.Away(k) != nil {
			t.Fatal("the folder for peers stops no kind")
		}
	}
	h.set("/downloads", gone)
	h.after(storage.CheckEvery)
	h.wantCalls(c, "pause a", "pause b")
	for _, k := range domain.MediaKinds {
		if h.w.Away(k) == nil {
			t.Fatalf("%s goes on without its download folder", k)
		}
	}
}

func TestAnInactiveKindIsLeftAlone(t *testing.T) {
	h := newWorld(t).need("/movies", domain.KindMovie, "").need("/movies/dl", "", "qb").need("/downloads", "", "qb")
	c := h.client("qb", at("a", "/movies/dl"), at("mine", "/downloads"), at("other", "/downloads"))
	h.own = map[domain.ObjectKey]map[string]storage.Own{"qb": {"mine": {Kind: domain.KindMovie, Unfinished: true}}}
	h.inactive[domain.KindMovie] = true
	h.start().check()
	for _, p := range []string{"/movies", "/movies/dl", "/downloads"} {
		h.set(p, gone)
	}
	h.after(storage.CheckEvery)
	h.wantCalls(c, "pause other")
	for _, k := range domain.MediaKinds {
		h.inactive[k] = true
	}
	_ = c.Resume(context.Background(), "other")
	c.took()
	h.after(storage.CheckEvery)
	h.wantCalls(c)
}

func TestAnUnreachableClientIsTriedAgain(t *testing.T) {
	h := newWorld(t).need("/movies", domain.KindMovie, "").need("/movies/dl", "", "qb")
	c := h.client("qb", at("a", "/movies/dl"))
	h.start().check()
	c.down = errors.New("connection refused")
	h.set("/movies/dl", gone)
	h.after(storage.CheckEvery)
	h.wantCalls(c)
	c.down = nil
	h.after(storage.CheckEvery)
	h.wantCalls(c, "pause a")
	c.down = errors.New("connection refused")
	h.set("/movies/dl", fine("/movies/dl"))
	h.after(time.Hour)
	h.after(storage.HoldOff)
	h.after(storage.CheckEvery)
	h.wantCalls(c)
	c.down = nil
	h.after(storage.CheckEvery)
	h.wantCalls(c, "resume a")
	if n := strings.Count(h.logs.String(), "trying again"); n != 2 {
		t.Fatalf("each trouble is logged once, not %d times:\n%s", n, &h.logs)
	}
}

func TestAClientIsLeftInPeaceWhileAllIsWell(t *testing.T) {
	h := newWorld(t).need("/movies", domain.KindMovie, "")
	c := h.client("qb", at("a", "/movies/dl"))
	h.start().check()
	h.after(storage.CheckEvery)
	if c.lists != 0 {
		t.Fatal("asked for its downloads", c.lists)
	}
	h.set("/movies", gone)
	h.after(storage.CheckEvery)
	if c.lists != 1 {
		t.Fatal(c.lists)
	}
}

func TestTheRecordSurvivesARestart(t *testing.T) {
	h := newWorld(t).need("/movies", domain.KindMovie, "").need("/movies/dl", "", "qb")
	c := h.client("qb", at("a", "/movies/dl"), paused(at("user", "/movies/dl")))
	h.start().check()
	h.set("/movies/dl", gone)
	h.after(storage.CheckEvery)
	h.wantCalls(c, "pause a")
	h.set("/movies/dl", fine("/movies/dl"))
	h.after(time.Minute)

	h.start()
	if h.w.Away("", "/movies/dl/x") == nil {
		t.Fatal("the gate is closed before the first look")
	}
	h.after(storage.HoldOff)
	h.wantCalls(c) // the hold-off starts over
	h.after(storage.HoldOff)
	h.wantCalls(c, "resume a")
	if h.events() != "1 away 1 back" {
		t.Fatal(h.events())
	}
}

func TestAFlappingFolderTellsOnceAndResumesOnce(t *testing.T) {
	h := newWorld(t).need("/movies", domain.KindMovie, "").need("/movies/dl", "", "qb").need("/tv", domain.KindTV, "")
	c := h.client("qb", at("a", "/movies/dl"))
	h.start().check()
	for range 10 {
		h.set("/movies/dl", gone)
		h.set("/tv", gone)
		h.after(storage.CheckEvery)
		h.set("/movies/dl", fine("/movies/dl"))
		h.set("/tv", fine("/tv"))
		h.after(storage.CheckEvery)
		h.after(storage.CheckEvery)
	}
	h.wantCalls(c, "pause a")
	if h.events() != "1 away 0 back" {
		t.Fatal(h.events())
	}
	h.after(storage.HoldOff)
	h.after(storage.HoldOff)
	h.wantCalls(c, "resume a")
	if h.events() != "1 away 1 back" || h.returned != 1 {
		t.Fatal(h.events(), h.returned)
	}
}

func TestOneSlowAnswerPausesNothing(t *testing.T) {
	h := newWorld(t).need("/movies", domain.KindMovie, "").need("/movies/dl", "", "qb")
	c := h.client("qb", at("a", "/movies/dl"))
	h.start().check()
	h.set("/movies/dl", storage.Reading{Err: errors.New("input/output error")})
	h.after(storage.CheckEvery)
	h.wantCalls(c)
	err := h.w.Away(domain.KindMovie)
	if err == nil || err.Error() != "waiting for storage: /movies/dl cannot be read (input/output error)" {
		t.Fatal(err)
	}
	if _, ok := h.health.Get(storage.Ref); ok || h.events() != "0 away 0 back" {
		t.Fatal("a doubt is not told")
	}
	h.after(storage.CheckEvery)
	h.wantCalls(c, "pause a")
}

func TestAUserWhoPausesADownloadKeepsItPaused(t *testing.T) {
	h := newWorld(t).need("/movies", domain.KindMovie, "").need("/movies/dl", "", "qb")
	c := h.client("qb", at("A", "/movies/dl"), at("B", "/movies/dl"))
	h.start().check()
	h.set("/movies/dl", gone)
	h.after(storage.CheckEvery)
	h.w.Release(context.Background(), "qb", "A")
	h.w.Release(context.Background(), "qb", "unknown")
	h.set("/movies/dl", fine("/movies/dl"))
	c.took()
	h.after(time.Hour)
	h.after(storage.HoldOff)
	h.wantCalls(c, "resume b")
}

func TestADownloadThatStopsAgainIsLetGo(t *testing.T) {
	h := newWorld(t).need("/movies", domain.KindMovie, "").need("/movies/dl", "", "qb")
	c := h.client("qb", at("a", "/movies/dl"))
	h.start().check()
	h.set("/movies/dl", gone)
	h.after(storage.CheckEvery)
	c.took()
	c.sticky["a"] = true
	h.set("/movies/dl", fine("/movies/dl"))
	h.after(time.Hour)
	h.after(storage.HoldOff)
	for range 5 {
		h.after(storage.CheckEvery)
	}
	h.wantCalls(c, "resume a", "resume a", "resume a")
	if h.w.IsPaused("qb", "a") {
		t.Fatal("still on the list")
	}
}

func TestARemovedClientIsForgotten(t *testing.T) {
	h := newWorld(t).need("/movies", domain.KindMovie, "").need("/movies/dl", "", "qb")
	h.client("qb", at("a", "/movies/dl"))
	h.start().check()
	h.set("/movies/dl", gone)
	h.after(storage.CheckEvery)
	h.clients, h.needs = nil, h.needs[:1]
	h.after(storage.CheckEvery)
	if h.w.IsPaused("qb", "a") || h.w.Away("", "/movies/dl") != nil {
		t.Fatal("a client and its folder that are not set up any more are forgotten")
	}
	if fs, _ := h.st.Storage().Folders(context.Background()); len(fs) != 1 {
		t.Fatalf("%+v", fs)
	}
	if h.events() != "1 away 1 back" {
		t.Fatal(h.events())
	}
}

func TestSwitchingWaitingOffResumesEverything(t *testing.T) {
	h := newWorld(t).need("/movies", domain.KindMovie, "").need("/movies/dl", "", "qb")
	c := h.client("qb", at("a", "/movies/dl"))
	h.start().check()
	h.set("/movies/dl", gone)
	h.after(storage.CheckEvery)
	c.took()
	h.needs = nil
	h.after(storage.CheckEvery)
	h.wantCalls(c, "resume a")
	if h.w.Away(domain.KindMovie, "/movies/dl") != nil {
		t.Fatal("nothing waits")
	}
}

func TestTheFoldersOfAnUnreachableClientStayWatched(t *testing.T) {
	h := newWorld(t).need("/movies", domain.KindMovie, "").need("/downloads", "", "qb").need("/other", "", "sab")
	h.start().check()
	h.start() // from the database
	h.needs = []storage.Need{h.needs[0], {Client: "qb", Unread: true}}
	h.set("/downloads", gone)
	h.set("/other", gone)
	h.check()
	if h.w.Away("", "/downloads") == nil || h.w.Away("", "/other") != nil {
		t.Fatal("the folders of the client that is set up are remembered")
	}
}

func TestDownloadersLootarrRunsItselfAreNotPaused(t *testing.T) {
	h := newWorld(t).need("/music", domain.KindMusic, "")
	c := h.client("src", at("a", "/music/dl"))
	c.protocol = domain.ProtoSource
	n := h.client("sab", at("n", "/music/dl"))
	n.protocol = domain.ProtoUsenet
	h.start().check()
	h.set("/music", gone)
	h.after(storage.CheckEvery)
	h.wantCalls(c)
	h.wantCalls(n, "pause n")
}

func TestNothingIsPausedWithoutTheListOfDownloads(t *testing.T) {
	h := newWorld(t).need("/movies", domain.KindMovie, "")
	c := h.client("qb", at("a", "/movies/dl"))
	h.ownErr = errors.New("database is busy")
	h.start()
	h.set("/movies", gone)
	h.expected["/movies"] = 1
	h.check()
	h.wantCalls(c)
	h.ownErr = nil
	h.check()
	h.wantCalls(c, "pause a")
}

func TestTheUserIsToldWhatWaits(t *testing.T) {
	h := newWorld(t).need("/movies", domain.KindMovie, "").need("/tv", domain.KindTV, "")
	h.client("qb", at("a", "/movies/x"), at("b", "/movies/x"))
	h.start().check()
	if _, ok := h.health.Get(storage.Ref); ok {
		t.Fatal("no item while all is well")
	}
	h.set("/movies", gone)
	h.after(storage.CheckEvery)
	item, _ := h.health.Get(storage.Ref)
	if item.Status != domain.HealthFailing || item.LastErrorMessage != "/movies is missing. Imports, searches and transfers there wait; 2 downloads are paused" {
		t.Fatalf("%+v", item)
	}
	if d := h.pub.Of(domain.EvStorageAway)[0].Data.(domain.StorageEventData); len(d.Folders) != 1 || d.Folders[0].Path != "/movies" {
		t.Fatalf("%+v", d)
	}
	h.after(storage.CheckEvery)
	if again, _ := h.health.Get(storage.Ref); again.ConsecutiveFailures != 1 {
		t.Fatal("the same trouble is reported once")
	}
	h.set("/tv", gone)
	h.set("/movies", fine("/movies"))
	h.after(storage.CheckEvery)
	item, _ = h.health.Get(storage.Ref)
	if item.LastErrorMessage != "/movies is back and must stay for a while first; /tv is missing. Imports, searches and transfers there wait; 2 downloads are paused" {
		t.Fatalf("%+v", item)
	}
	h.set("/tv", fine("/tv"))
	h.after(storage.HoldOff)
	if h.events() != "1 away 0 back" || h.returned != 1 {
		t.Fatal("one folder is back, the outage goes on", h.events())
	}
	h.after(storage.HoldOff)
	h.after(storage.CheckEvery)
	if item, _ = h.health.Get(storage.Ref); item.Status != domain.HealthOK || h.events() != "1 away 1 back" {
		t.Fatalf("%+v %s", item, h.events())
	}
}

func TestReturnedAt(t *testing.T) {
	h := newWorld(t).need("/movies", domain.KindMovie, "").need("/tv", domain.KindTV, "")
	h.start().check()
	h.set("/movies", gone)
	h.after(storage.CheckEvery)
	h.set("/movies", fine("/movies"))
	h.after(storage.CheckEvery)
	h.after(storage.HoldOff)
	if !h.w.ReturnedAt(domain.KindMovie).Equal(h.now) || !h.w.ReturnedAt("", "/movies/a").Equal(h.now) || !h.w.ReturnedAt(domain.KindTV, "/x").IsZero() ||
		!h.w.ReturnedAt("", "/x").IsZero() {
		t.Fatal(h.w.ReturnedAt(domain.KindMovie))
	}
}

// The real failure of a hard network mount: the call never returns.
func TestStorageThatNeverAnswersIsWaitedForWithOneCall(t *testing.T) {
	h := newWorld(t).need("/movies", domain.KindMovie, "").need("/movies/dl", "", "qb").need("/tv", domain.KindTV, "")
	h.limit = 20 * time.Millisecond
	c := h.client("qb", at("a", "/movies/dl"), at("b", "/tv/dl"))
	h.start().check()
	release := make(chan struct{})
	h.mu.Lock()
	h.hang["/movies"], h.hang["/movies/dl"] = release, release
	h.reads = map[string]int{}
	h.mu.Unlock()
	h.after(storage.CheckEvery)
	h.wantCalls(c)
	for range 50 {
		h.after(storage.CheckEvery)
	}
	h.wantCalls(c, "pause a")
	h.mu.Lock()
	reads := h.reads["/movies"]
	h.hang = map[string]chan struct{}{}
	h.mu.Unlock()
	if reads != 1 {
		t.Fatalf("%d calls to storage that does not answer", reads)
	}
	if err := h.w.Away(domain.KindMovie); err == nil || !strings.Contains(err.Error(), "/movies does not answer") {
		t.Fatal(err)
	}
	close(release)
	testkit.Eventually(t, 5*time.Second, "the download goes on once the storage answers again", func() bool {
		h.after(storage.HoldOff)
		return slices.Equal(c.took(), []string{"resume a"})
	})
}

func TestBeginWaitsAsLongAsItMay(t *testing.T) {
	h := newWorld(t).need("/movies", domain.KindMovie, "").need("/tv", domain.KindTV, "")
	h.limit = time.Minute
	release := make(chan struct{})
	defer close(release)
	h.hang["/movies"] = release
	h.start()
	begun := time.Now()
	h.w.Begin(context.Background(), 20*time.Millisecond)
	if d := time.Since(begun); d > 5*time.Second {
		t.Fatalf("took %v", d)
	}
	if h.w.Away(domain.KindMovie) == nil || h.w.Away(domain.KindTV) != nil {
		t.Fatal("what did not answer waits")
	}
	if fs, _ := h.st.Storage().Folders(context.Background()); len(fs) != 2 {
		t.Fatalf("remembered: %+v", fs)
	}
}

func TestConfirmLooksAgainAtTheFoldersConcerned(t *testing.T) {
	h := newWorld(t).need("/movies", domain.KindMovie, "").need("/tv", domain.KindTV, "").need("/x", "", "")
	h.start().check()
	h.set("/movies", gone)
	h.set("/tv", gone)
	h.set("/x", gone)
	if h.w.Confirm(context.Background(), domain.KindMovie, "/x/y") == nil {
		t.Fatal("the loss is seen at once")
	}
	if h.w.Away(domain.KindTV) != nil || h.w.Away("", "/x") == nil {
		t.Fatal("only the folders concerned were looked at")
	}
}

func TestACancelledCheckLearnsNothing(t *testing.T) {
	h := newWorld(t).need("/movies", domain.KindMovie, "")
	h.start().check()
	release := make(chan struct{})
	defer close(release)
	h.hang["/movies"] = release
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(10*time.Millisecond, cancel)
	if err := h.w.Check(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if h.w.Away(domain.KindMovie) != nil || h.returned != 0 {
		t.Fatal("a shutdown is not an outage, and no return")
	}
}

func TestPlanCases(t *testing.T) {
	now := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	old := now.Add(-storage.ForgetAfter)
	never := func(plugin.Snapshot) bool { return false }
	always := func(plugin.Snapshot) bool { return true }
	unknown := at("u", "")
	unknown.PauseUnknown = true
	a := storage.Plan([]plugin.Snapshot{unknown, at("x", "")}, nil, always, always, now)
	if len(a.Pause) != 1 || a.Pause[0].DownloadID != "x" {
		t.Fatalf("a client that cannot tell a pause is left alone: %+v", a)
	}
	mine := map[string]storage.Paused{"kept": {ID: "kept", At: old}, "lost": {ID: "lost", At: old.Add(-1)}}
	if a := storage.Plan(nil, mine, never, never, now); !slices.Equal(a.Drop, []string{"lost"}) || a.Resume != nil {
		t.Fatalf("%+v", a)
	}
	mine = map[string]storage.Paused{"x": {ID: "x", At: now.Add(-3 * storage.ForgetAfter)}}
	if a := storage.Plan([]plugin.Snapshot{paused(at("X", ""))}, mine, always, always, now); len(a.Resume)+len(a.Drop)+len(a.Pause) != 0 {
		t.Fatalf("a long outage forgets nothing: %+v", a)
	}
	mine = map[string]storage.Paused{"x": {ID: "x", At: now}}
	if a := storage.Plan([]plugin.Snapshot{paused(at("X", ""))}, mine, never, always, now); len(a.Resume)+len(a.Drop)+len(a.Pause) != 0 {
		t.Fatalf("a doubtful folder holds the resume: %+v", a)
	}
}

func TestAClientThatRefusesIsNotAskedForAll(t *testing.T) {
	h := newWorld(t).need("/movies", domain.KindMovie, "")
	var list []plugin.Snapshot
	for i := range 9 {
		list = append(list, at(fmt.Sprint(i), "/movies/x"))
	}
	c := &refusing{client: client{list: list, protocol: domain.ProtoTorrent}, refuse: map[string]bool{"0": true, "1": true, "3": true, "4": true, "5": true}}
	h.clients = []storage.Client{{Key: "qb", Impl: c}}
	h.start().check()
	h.set("/movies", gone)
	h.after(storage.CheckEvery)
	if want := []string{"0", "1", "2", "3", "4", "5"}; !slices.Equal(c.asked, want) {
		t.Fatalf("asked %v, want %v", c.asked, want)
	}
	if logs := h.logs.String(); strings.Count(logs, "download paused") != 1 || !strings.Contains(logs, "no: 0") || strings.Contains(logs, "no: 1") {
		t.Fatalf("one was paused, the first refusal is told:\n%s", logs)
	}
}

type refusing struct {
	client
	refuse map[string]bool
	asked  []string
}

func (r *refusing) Pause(ctx context.Context, id string) error {
	r.asked = append(r.asked, id)
	if r.refuse[id] {
		return errors.New("no: " + id)
	}
	return r.client.Pause(ctx, id)
}

func (h *world) known() string {
	h.t.Helper()
	fs, err := h.st.Storage().Folders(context.Background())
	if err != nil {
		h.t.Fatal(err)
	}
	var out []string
	for _, f := range fs {
		out = append(out, fmt.Sprintf("%s %s on %s for %v", f.Path, f.Phase, f.Mount, f.Clients))
	}
	slices.Sort(out)
	return strings.Join(out, "; ")
}

func TestOnlyWhatChangedIsRecorded(t *testing.T) {
	h := newWorld(t).need("/movies", domain.KindMovie, "")
	h.start()
	step := func(what string, saves, lines int, known string) {
		t.Helper()
		h.saves = 0
		h.logs.Reset()
		h.after(storage.CheckEvery)
		if n := strings.Count(h.logs.String(), "storage folder changed"); h.saves != saves || n != lines || h.known() != known {
			t.Fatalf("%s: %d saves, %d log lines, known %s", what, h.saves, n, h.known())
		}
	}
	step("first seen", 1, 0, "/movies ready on /movies for []")
	step("the same", 0, 0, "/movies ready on /movies for []")
	h.need("/movies", "", "qb")
	step("a client", 1, 0, "/movies ready on /movies for [qb]")
	h.set("/movies", fine("/movies/disk")) // a disk mounted deeper
	step("another disk", 1, 0, "/movies ready on /movies/disk for [qb]")
	h.set("/movies", fine("")) // there, but it cannot be told where
	step("no mount point", 0, 0, "/movies ready on /movies/disk for [qb]")
	h.set("/movies", gone)
	step("lost", 1, 1, "/movies away on /movies/disk for [qb]")
	h.set("/movies", storage.Reading{Mount: "/", Empty: true})
	step("another reason", 1, 0, "/movies away on /movies/disk for [qb]")
	step("the disk below is not taken for the right one", 0, 0, "/movies away on /movies/disk for [qb]")
	h.needs = h.needs[:0]
	h.need("/tv", domain.KindTV, "")
	step("no longer needed", 1, 0, "/tv ready on /tv for []")
	step("still needed", 0, 0, "/tv ready on /tv for []")
}

func TestAnEmptyDownloadFolderIsFine(t *testing.T) {
	h := newWorld(t).need("/downloads", "", "qb")
	h.set("/downloads", storage.Reading{Mount: "/", Empty: true})
	h.start().check()
	h.expected["/downloads"] = 2 // downloads that merely may be there
	h.after(storage.CheckEvery)
	if err := h.w.Away("", "/downloads"); err != nil {
		t.Fatal(err)
	}
}

func TestASaveFolderThatIsALibraryServesThatLibrary(t *testing.T) {
	h := newWorld(t).need("/media", domain.KindTV, "").need("/media/movies", domain.KindMovie, "").need("/media/movies", "", "qb")
	h.start().check()
	h.set("/media/movies", gone)
	h.after(storage.CheckEvery)
	if h.w.Away(domain.KindMovie) == nil || h.w.Away(domain.KindTV) != nil {
		t.Fatal("only movies are lost")
	}
}

func TestTheMessageCountsTheDownloads(t *testing.T) {
	for n, want := range map[int]string{0: "there wait", 1: "there wait; 1 download is paused", 3: "there wait; 3 downloads are paused"} {
		h := newWorld(t).need("/movies", domain.KindMovie, "")
		var list []plugin.Snapshot
		for i := range n {
			list = append(list, at(fmt.Sprint(i), "/movies/x"))
		}
		h.client("qb", list...)
		h.start().check()
		h.set("/movies", gone)
		h.after(storage.CheckEvery)
		if item, _ := h.health.Get(storage.Ref); !strings.HasSuffix(item.LastErrorMessage, want) {
			t.Errorf("%d: %s", n, item.LastErrorMessage)
		}
	}
}

func TestTheWatchReadsTheRealDisk(t *testing.T) {
	h := newWorld(t)
	dir := t.TempDir()
	w, err := storage.New(context.Background(), storage.Deps{Repo: h.st.Storage(), Health: h.health, Pub: h.pub,
		Needs: func(context.Context) []storage.Need {
			return []storage.Need{{Path: dir + "/movies", Kind: domain.KindMovie}}
		},
		Samples: func(context.Context, storage.Need) ([]string, bool) { return nil, true },
		Clients: func() []storage.Client { return nil },
		Own:     func(context.Context) (map[domain.ObjectKey]map[string]storage.Own, error) { return nil, nil },
		Active:  func(domain.MediaKind) bool { return true }})
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		do   func(string, os.FileMode) error
		away bool
	}{{os.Mkdir, false}, {func(p string, _ os.FileMode) error { return os.Remove(p) }, true}} {
		if err := errors.Join(step.do(dir+"/movies", 0o755), w.Check(context.Background())); err != nil {
			t.Fatal(err)
		}
		if err := w.Away(domain.KindMovie); (err != nil) != step.away {
			t.Fatal(err)
		}
	}
}
