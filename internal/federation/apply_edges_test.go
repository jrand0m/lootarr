// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/movies"
	"github.com/jrand0m/lootarr/internal/music"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/tv"
)

// logBuffer keeps what the service logs.
type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *logBuffer) has(msg string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return strings.Contains(b.buf.String(), msg)
}

// logged routes the node's log to a buffer.
func logged(n *node) *logBuffer {
	b := &logBuffer{}
	prev := n.deps
	n.deps = func(d *federation.Deps) {
		if prev != nil {
			prev(d)
		}
		d.Log = slog.New(slog.NewTextHandler(b, nil))
	}
	return b
}

var errDown = errors.New("library down")

// unreadableMovies lists its movies but cannot read one by id.
type unreadableMovies struct{ federation.Movies }

func (unreadableMovies) Get(context.Context, int64) (domain.Movie, error) {
	return domain.Movie{}, errDown
}

func TestAPeerValueForAFieldNeverSeenHereWinsOverALocalAdd(t *testing.T) {
	n := newNode(t, nil).start()
	n.receive(n.set("ee", movie, "monitored", "false"))
	_, _, _ = n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: 603})
	n.deliver()
	sameOps(t, n.own(), "add "+movie, `set profile="hd1080p"`, `set minAvailability="released"`)
}

func TestRoutineWorkLogsNoWarnings(t *testing.T) {
	n := newNode(t, nil)
	log := logged(n)
	n.start()
	_, _, _ = n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: 603})
	n.deliver()
	n.s.OnEvent(bg, domain.Event{Type: domain.EvItemDeleted, Kind: domain.KindMovie,
		Items: []domain.EventItem{{Ref: domain.ItemRef{Kind: domain.KindMovie, ID: 42}}}, Data: domain.ItemEventData{Origin: "user"}})
	n.s.OnDropped(bg)
	n.s.Settle()
	n.lib.MetadataDown(true)
	n.receive(n.from("ee").Add(key2(t, "movie:tmdb:604")))
	if err := n.s.ApplyPending(bg); err != nil {
		t.Fatal(err)
	}
	for _, msg := range []string{"federation: capture", "federation: reconcile", "federation: mark pending", "federation: retry"} {
		if log.has(msg) {
			t.Errorf("logged %q", msg)
		}
	}
}

func TestARetryThatFailsIsLogged(t *testing.T) {
	n := newNode(t, nil)
	n.movies = unreadableMovies{n.lib.Movies()}
	log := logged(n)
	n.start()
	if err := n.st.PutObserved(bg, store.FedObserved{ItemKey: movie, LocalKind: "movie", LocalID: 5, ApplyError: "metadata down",
		Projection: "{}", Dots: "[]", Pending: "{}"}); err != nil {
		t.Fatal(err)
	}
	if err := n.s.ApplyPending(bg); err != nil || !log.has("federation: retry") {
		t.Fatalf("not logged: %v", err)
	}
	if log.has("federation: mark pending") {
		t.Fatal("keeping the item pending was logged as a failure")
	}
}

func TestACaptureTheLibraryCannotReadIsLogged(t *testing.T) {
	n := newNode(t, nil)
	n.movies = unreadableMovies{n.lib.Movies()}
	log := logged(n)
	n.start()
	_, _, _ = n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: 603})
	n.deliver()
	if !log.has("federation: capture") {
		t.Fatal("not logged")
	}
}

// Reconcile reads the items its scan found from the scan, not again by id.
func TestReconcileUsesTheScannedItems(t *testing.T) {
	n := newNode(t, nil)
	n.movies = unreadableMovies{n.lib.Movies()}
	_, _, _ = n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: 603})
	n.start()
	if err := n.s.Reconcile(bg); err != nil {
		t.Fatal(err)
	}
	if !n.doc(movie).Present() {
		t.Fatal("not captured")
	}
}

func TestReconcileLeavesItemsNeverInTheLibraryAlone(t *testing.T) {
	n := newNode(t, nil).start()
	if err := n.st.PutObserved(bg, store.FedObserved{ItemKey: movie, LocalKind: "movie", ApplyError: "metadata down",
		Projection: "{}", Dots: "[]", Pending: "{}"}); err != nil {
		t.Fatal(err)
	}
	if err := n.s.Reconcile(bg); err != nil {
		t.Fatal(err)
	}
	if o := observed(t, n, movie); o.ApplyError != "metadata down" {
		t.Fatalf("row %+v", o)
	}
}

func TestReconcileNoticesEveryItemDeletedWhileAway(t *testing.T) {
	n := newNode(t, nil).start()
	a, _, _ := n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: 603})
	b, _, _ := n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: 604})
	n.deliver()
	n.lib.Movies().Delete(bg, a.ID)
	n.lib.Movies().Delete(bg, b.ID)
	n.skip()
	if err := n.s.Reconcile(bg); err != nil {
		t.Fatal(err)
	}
	if n.doc(movie).Present() || n.doc("movie:tmdb:604").Present() {
		t.Fatal("a deletion while away was not captured")
	}
}

func TestACaptureThatChangesNothingSchedulesNoPush(t *testing.T) {
	n := newNode(t, nil).start()
	m, _, _ := n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: 603})
	n.deliver()
	n.clock.Advance(n.cfg.PushDelay)
	n.s.Settle()
	before := n.clock.Pending()
	n.s.OnEvent(bg, domain.Event{Type: domain.EvItemUpdated, Kind: domain.KindMovie, Items: []domain.EventItem{m.EventItem()},
		Data: domain.ItemEventData{Origin: "user"}})
	if got := n.clock.Pending(); got != before {
		t.Fatalf("%d timers armed, %d before", got, before)
	}
}

func TestARelayedRemovalIsCreditedToTheNodeThatMadeIt(t *testing.T) {
	n := newNode(t, nil).start()
	remoteMovie(n, map[string]string{"monitored": "true"})
	n.lib.ResetCalls()
	var dots []crdt.Dot
	for d := range n.doc(movie).Adds {
		dots = append(dots, d)
	}
	rm, _ := n.from("ff").Remove(key2(t, movie), dots)
	n.receive(rm)
	if calls := n.lib.Calls(); len(calls) != 1 || calls[0].Actor != "federation:ff" {
		t.Fatalf("calls %+v", calls)
	}
}

// countingTV and countingMusic count top-level updates and can fail them.
type countingTV struct {
	federation.TV
	updates *int
	fail    bool
}

func (c countingTV) Update(ctx context.Context, id int64, p tv.Patch) (domain.Series, error) {
	*c.updates++
	if c.fail {
		return domain.Series{}, errDown
	}
	return c.TV.Update(ctx, id, p)
}

type countingMusic struct {
	federation.Music
	updates *int
	fail    bool
}

func (c countingMusic) Update(ctx context.Context, id int64, p music.Patch) (domain.Artist, error) {
	*c.updates++
	if c.fail {
		return domain.Artist{}, errDown
	}
	return c.Music.Update(ctx, id, p)
}

func seriesNode(t *testing.T, seasons map[int]int, fail bool) (*node, *int) {
	t.Helper()
	n := newNode(t, nil)
	updates := new(int)
	n.deps = func(d *federation.Deps) { d.TV = countingTV{n.lib.TV(), updates, fail} }
	n.start()
	n.lib.KnowSeries(1399, seasons)
	n.receive(n.from("ee").Add(key2(t, "tv:tmdb:1399")))
	n.lib.ResetCalls()
	return n, updates
}

func TestAnEpisodeChangeSetsOnlyThatEpisode(t *testing.T) {
	n, updates := seriesNode(t, map[int]int{1: 2}, false)
	n.receive(n.set("ee", "tv:tmdb:1399", "episode.S01E02.monitored", "true"))
	if ops := n.lib.Ops(); len(ops) != 1 || !strings.HasPrefix(ops[0], "tv.episodes ") || *updates != 0 {
		t.Fatalf("calls %q, %d updates", ops, *updates)
	}
	n.deliver()
	if got := n.own(); len(got) != 0 {
		t.Fatalf("echo: %v", opsOf(got))
	}
	series, _ := n.lib.TV().ByTMDB(1399)
	off := false
	_, _ = n.lib.TV().Update(bg, series.ID, tv.Patch{Monitored: &off})
	n.deliver()
	sameOps(t, n.own(), "set monitored=false")
}

func TestASeasonChangeLeavesEpisodesThatAlreadyAgree(t *testing.T) {
	n, _ := seriesNode(t, map[int]int{1: 2}, false)
	k := "tv:tmdb:1399"
	n.receive(n.set("ee", k, "episode.S01E01.monitored", "true"))
	n.lib.ResetCalls()
	n.receive(n.set("ee", k, "season.1.monitored", "true"))
	if ops := n.lib.Ops(); !slices.Equal(ops, []string{"tv.season 1 S01 monitored=true"}) {
		t.Fatalf("calls %q", ops)
	}
}

func TestATwoDigitSeasonKeepsItsEpisodesThatDiffer(t *testing.T) {
	n, _ := seriesNode(t, map[int]int{10: 1}, false)
	k := "tv:tmdb:1399"
	n.receive(n.set("ee", k, "episode.S10E01.monitored", "false"))
	n.lib.ResetCalls()
	n.receive(n.set("ee", k, "season.10.monitored", "true"))
	ops := n.lib.Ops()
	if len(ops) != 2 || ops[0] != "tv.season 1 S10 monitored=true" || !strings.HasSuffix(ops[1], "monitored=false") {
		t.Fatalf("calls %q", ops)
	}
}

func TestAFailedSeriesUpdateLeavesTheItemPending(t *testing.T) {
	n, _ := seriesNode(t, map[int]int{1: 1}, true)
	n.receive(n.set("ee", "tv:tmdb:1399", "profile", `"uhd"`))
	if o := observed(t, n, "tv:tmdb:1399"); !strings.Contains(o.ApplyError, errDown.Error()) {
		t.Fatalf("row %+v", o)
	}
}

func artistNode(t *testing.T, fail bool) (*node, *int) {
	t.Helper()
	n := newNode(t, nil)
	updates := new(int)
	n.deps = func(d *federation.Deps) { d.Music = countingMusic{n.lib.Music(), updates, fail} }
	n.start()
	n.lib.KnowArtist(artist, albumA)
	n.receive(n.from("ee").Add(key2(t, "music:mb:"+artist)))
	n.lib.ResetCalls()
	return n, updates
}

func TestAnAlbumChangeDoesNotUpdateTheArtist(t *testing.T) {
	n, updates := artistNode(t, false)
	n.receive(n.set("ee", "music:mb:"+artist, "album."+albumA+".monitored", "true"))
	if ops := n.lib.Ops(); len(ops) != 1 || *updates != 0 {
		t.Fatalf("calls %q, %d updates", ops, *updates)
	}
}

func TestAFailedArtistUpdateLeavesTheItemPending(t *testing.T) {
	n, _ := artistNode(t, true)
	k := "music:mb:" + artist
	n.receive(n.set("ee", k, "profile", `"lossless"`))
	if o := observed(t, n, k); !strings.Contains(o.ApplyError, errDown.Error()) {
		t.Fatalf("row %+v", o)
	}
}

func TestRetryingPendingItemsLeavesSettledOnesAlone(t *testing.T) {
	n := newNode(t, nil).start()
	m, _, _ := n.lib.Movies().Add(bg, movies.AddRequest{TMDBID: 603})
	n.deliver()
	before := len(n.own())
	off := false
	_, _ = n.lib.Movies().Update(bg, m.ID, movies.Patch{Monitored: &off})
	n.skip()
	if err := n.s.ApplyPending(bg); err != nil {
		t.Fatal(err)
	}
	if got := n.own()[before:]; len(got) != 0 {
		t.Fatalf("captured %v", opsOf(got))
	}
}

func TestRetryingPendingItemsStopsWithTheService(t *testing.T) {
	n := newNode(t, nil).start()
	n.lib.MetadataDown(true)
	remoteMovie(n, map[string]string{"monitored": "true"})
	n.s.Stop()
	if err := n.s.ApplyPending(bg); !errors.Is(err, federation.ErrStopped) {
		t.Fatalf("err %v", err)
	}
}

func TestARemovedItemIsRemovedFromTheLibraryOnce(t *testing.T) {
	n := newNode(t, nil).start()
	remoteMovie(n, map[string]string{"monitored": "true"})
	var dots []crdt.Dot
	for d := range n.doc(movie).Adds {
		dots = append(dots, d)
	}
	rm, _ := n.from("ee").Remove(key2(t, movie), dots)
	n.receive(rm)
	n.receive(n.set("ee", movie, "profile", `"uhd"`))
	if got := appliedOps(n); len(got) != 1 {
		t.Fatalf("history %v", got)
	}
}

func TestOnlyAlbumEditionsAreLocked(t *testing.T) {
	n, _ := artistNode(t, false)
	n.receive(n.set("ee", "music:mb:"+artist, "disc.edition", `"`+ed1+`"`))
	if ops := n.lib.Ops(); len(ops) != 0 {
		t.Fatalf("calls %q", ops)
	}
}
