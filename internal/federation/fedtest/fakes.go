// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package fedtest

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation"
	"github.com/jrand0m/lootarr/internal/guard"
	"github.com/jrand0m/lootarr/internal/movies"
	"github.com/jrand0m/lootarr/internal/music"
	"github.com/jrand0m/lootarr/internal/tv"
)

// Publisher receives the library's item events.
type Publisher interface {
	Publish(domain.Event) (domain.Event, error)
}

// ErrMetadataDown is returned by adds while the metadata source is down.
var ErrMetadataDown = errors.New("metadata source unreachable")

// Library is one node's fake media library. Its three services behave like
// the real ones where the federation depends on it: adds are idempotent by
// provider id and take their structure from a fake metadata catalogue,
// every change publishes an item event carrying the change origin of its
// context, and nothing is ever deleted except by the test.
type Library struct {
	mu      sync.Mutex
	pub     Publisher
	next    int64
	movies  map[int64]domain.Movie
	series  map[int64]*seriesRec
	artists map[int64]*artistRec

	tvMeta    map[int64]map[int]int // TMDB id → season → episode count
	musicMeta map[string][]string   // artist MBID → album (release-group) MBIDs
	down      bool
	hook      func()
	calls     []Call
	searched  []domain.ItemRef
	profiles  map[domain.MediaKind][]string
}

type seriesRec struct {
	s       domain.Series
	seasons []domain.Season
	eps     []domain.Episode
}

type artistRec struct {
	a      domain.Artist
	albums []domain.Album
}

// Call is one write the federation (or a test) made, with the change
// origin of its context.
type Call struct {
	Op     string
	Actor  string
	Origin string
}

// NewLibrary is an empty library publishing to pub (nil: nowhere). Its
// profiles are hd1080p and uhd for movies and tv, standard and lossless
// for music; the first is the default.
func NewLibrary(pub Publisher) *Library {
	return &Library{pub: pub, movies: map[int64]domain.Movie{}, series: map[int64]*seriesRec{}, artists: map[int64]*artistRec{},
		tvMeta: map[int64]map[int]int{}, musicMeta: map[string][]string{},
		profiles: map[domain.MediaKind][]string{domain.KindMovie: {"hd1080p", "uhd"}, domain.KindTV: {"hd1080p", "uhd"},
			domain.KindMusic: {"standard", "lossless"}}}
}

// SetPublisher routes item events to pub.
func (l *Library) SetPublisher(pub Publisher) { l.mu.Lock(); l.pub = pub; l.mu.Unlock() }

// KnowSeries adds a series to the metadata catalogue: season → episodes.
func (l *Library) KnowSeries(tmdb int64, seasons map[int]int) {
	guard.Do(&l.mu, func() { l.tvMeta[tmdb] = seasons })
}

// KnowArtist adds an artist and its albums to the metadata catalogue.
func (l *Library) KnowArtist(mbid string, albums ...string) {
	guard.Do(&l.mu, func() { l.musicMeta[mbid] = albums })
}

// MetadataDown makes adds fail until it is called with false.
func (l *Library) MetadataDown(down bool) { l.mu.Lock(); l.down = down; l.mu.Unlock() }

// AfterFederationWrite runs fn after every write made with a federation
// change origin (once per write), to interleave a user's edit.
func (l *Library) AfterFederationWrite(fn func()) { l.mu.Lock(); l.hook = fn; l.mu.Unlock() }

// Calls lists the writes so far.
func (l *Library) Calls() []Call {
	return guard.Read(&l.mu, func() []Call { return slices.Clone(l.calls) })
}

// Ops lists the operations of the writes so far.
func (l *Library) Ops() []string {
	var out []string
	for _, c := range l.Calls() {
		out = append(out, c.Op)
	}
	return out
}

// ResetCalls forgets the writes so far.
func (l *Library) ResetCalls() { l.mu.Lock(); l.calls = nil; l.mu.Unlock() }

// Searched lists the normal searches requested.
func (l *Library) Searched() []domain.ItemRef {
	return guard.Read(&l.mu, func() []domain.ItemRef { return slices.Clone(l.searched) })
}

// Movies, TV and Music are the library's three services.
func (l *Library) Movies() *Movies { return &Movies{l} }
func (l *Library) TV() *TV         { return &TV{l} }
func (l *Library) Music() *Music   { return &Music{l} }

// write records a write under ctx's change origin and reports whether it
// came from the federation.
func (l *Library) write(ctx context.Context, format string, a ...any) bool {
	o, _ := domain.ChangeOriginOf(ctx)
	l.calls = append(l.calls, Call{Op: fmt.Sprintf(format, a...), Actor: o.Actor, Origin: o.Origin})
	return o.Origin == "federation"
}

// emit publishes an item event and runs the interleaving hook; call it
// without holding the lock.
func (l *Library) emit(ctx context.Context, fromFederation bool, t domain.EventType, kind domain.MediaKind, items []domain.EventItem, data domain.ItemEventData) {
	l.mu.Lock()
	pub, hook := l.pub, l.hook
	l.mu.Unlock()
	if pub != nil {
		_, _ = pub.Publish(domain.ItemEvent(ctx, t, kind, "user", items, data))
	}
	if fromFederation && hook != nil {
		hook()
	}
}

func (l *Library) id() int64 { l.next++; return l.next }

// ── profiles and searches ──────────────────────────────────────────────────

// SetProfiles replaces a kind's profile keys; the first is the default.
func (l *Library) SetProfiles(kind domain.MediaKind, keys ...string) {
	guard.Do(&l.mu, func() { l.profiles[kind] = keys })
}

// Known reports whether a profile key exists for kind.
func (l *Library) Known(kind domain.MediaKind, key string) bool {
	return guard.Read(&l.mu, func() bool { return slices.Contains(l.profiles[kind], key) })
}

// Default is the kind's default profile key.
func (l *Library) Default(kind domain.MediaKind) string {
	return guard.Read(&l.mu, func() string { return l.profiles[kind][0] })
}

// Search records a normal search request.
func (l *Library) Search(_ context.Context, item domain.ItemRef) error {
	guard.Do(&l.mu, func() { l.searched = append(l.searched, item) })
	return nil
}

// SearchOne finds nothing.
func (l *Library) SearchOne(context.Context, federation.Target, domain.ObjectKey) ([]domain.Release, error) {
	return nil, nil
}

// GrabHinted rejects every hint.
func (l *Library) GrabHinted(context.Context, federation.Target, federation.HintedRelease) (federation.Decision, error) {
	return federation.Decision{Reasons: []string{"no hinted grabs in this library"}}, nil
}

// DecideHinted rejects every hint.
func (l *Library) DecideHinted(context.Context, federation.Target, federation.HintedRelease) (federation.Decision, error) {
	return federation.Decision{Reasons: []string{"no hinted grabs in this library"}}, nil
}

// ── movies ─────────────────────────────────────────────────────────────────

// Movies is the fake movie service.
type Movies struct{ l *Library }

// Get returns a movie or movies.ErrNotFound.
func (m *Movies) Get(_ context.Context, id int64) (domain.Movie, error) {
	m.l.mu.Lock()
	defer m.l.mu.Unlock()
	mv, ok := m.l.movies[id]
	if !ok {
		return mv, movies.ErrNotFound
	}
	return mv, nil
}

// Each visits every movie in id order.
func (m *Movies) Each(_ context.Context, fn func(domain.Movie) error) error {
	return eachByID(m.l, m.l.movies, func(mv domain.Movie) domain.Movie { return mv }, movieID, fn)
}

// Add adds a movie, or returns the one with the same TMDB id unchanged.
func (m *Movies) Add(ctx context.Context, req movies.AddRequest) (domain.Movie, bool, error) {
	l := m.l
	l.mu.Lock()
	if l.down {
		l.mu.Unlock()
		return domain.Movie{}, false, ErrMetadataDown
	}
	for _, mv := range l.movies {
		if mv.TMDBID == req.TMDBID {
			l.mu.Unlock()
			return mv, false, nil
		}
	}
	mv := domain.Movie{ID: l.id(), TMDBID: req.TMDBID, Title: fmt.Sprintf("Movie %d", req.TMDBID), Monitored: req.Monitored == nil || *req.Monitored,
		ProfileKey: cmp.Or(req.ProfileKey, l.profiles[domain.KindMovie][0]), MinAvailability: domain.MinAvailability(cmp.Or(req.MinAvailability, "released"))}
	l.movies[mv.ID] = mv
	fed := l.write(ctx, "movies.add %d profile=%s monitored=%v minAvailability=%s search=%v", mv.TMDBID, mv.ProfileKey, mv.Monitored, mv.MinAvailability, req.SearchNow)
	l.mu.Unlock()
	l.emit(ctx, fed, domain.EvItemAdded, domain.KindMovie, []domain.EventItem{mv.EventItem()}, domain.ItemEventData{Origin: "user", Monitored: mv.Monitored})
	return mv, true, nil
}

// Update applies a patch; a root folder change is recorded (it would move
// the movie's folder).
func (m *Movies) Update(ctx context.Context, id int64, p movies.Patch) (domain.Movie, error) {
	l := m.l
	l.mu.Lock()
	mv, ok := l.movies[id]
	if !ok {
		l.mu.Unlock()
		return mv, movies.ErrNotFound
	}
	var changed []string
	set := func(name string, apply func()) { apply(); changed = append(changed, name) }
	if p.Monitored != nil {
		set(fmt.Sprintf("monitored=%v", *p.Monitored), func() { mv.Monitored = *p.Monitored })
	}
	if p.ProfileKey != nil {
		set("profile="+*p.ProfileKey, func() { mv.ProfileKey = *p.ProfileKey })
	}
	if p.MinAvailability != nil {
		set("minAvailability="+*p.MinAvailability, func() { mv.MinAvailability = domain.MinAvailability(*p.MinAvailability) })
	}
	if p.RootFolder != nil {
		set("rootFolder="+*p.RootFolder, func() { mv.RootFolder = *p.RootFolder })
	}
	l.movies[id] = mv
	fed := l.write(ctx, "movies.update %d %s", id, strings.Join(changed, " "))
	l.mu.Unlock()
	l.emit(ctx, fed, domain.EvItemUpdated, domain.KindMovie, []domain.EventItem{mv.EventItem()}, domain.ItemEventData{Monitored: mv.Monitored, Changed: changed})
	return mv, nil
}

// Delete removes a movie as its owner would (never called by the
// federation) and publishes item.deleted.
func (m *Movies) Delete(ctx context.Context, id int64) {
	remove(ctx, m.l, m.l.movies, id, "movies.delete", domain.KindMovie, domain.Movie.EventItem)
}

// ByTMDB finds a movie.
func (m *Movies) ByTMDB(tmdb int64) (domain.Movie, bool) {
	return findValue(m.l, m.l.movies, func(mv domain.Movie) (domain.Movie, bool) { return mv, mv.TMDBID == tmdb })
}

// ── tv ─────────────────────────────────────────────────────────────────────

// TV is the fake TV service.
type TV struct{ l *Library }

func (t *TV) rec(id int64) (*seriesRec, error) { return recOf(t.l.series, id, tv.ErrNotFound) }

// Series returns a series or tv.ErrNotFound.
func (t *TV) Series(_ context.Context, id int64) (domain.Series, error) {
	return readRec(t.l, t.l.series, id, tv.ErrNotFound, func(r *seriesRec) domain.Series { return r.s })
}

// Seasons lists a series' seasons.
func (t *TV) Seasons(_ context.Context, id int64) ([]domain.Season, error) {
	return readRec(t.l, t.l.series, id, tv.ErrNotFound, func(r *seriesRec) []domain.Season { return slices.Clone(r.seasons) })
}

// Episodes lists a series' episodes.
func (t *TV) Episodes(_ context.Context, id int64) ([]domain.Episode, error) {
	return readRec(t.l, t.l.series, id, tv.ErrNotFound, func(r *seriesRec) []domain.Episode { return slices.Clone(r.eps) })
}

// Episode returns one episode.
func (t *TV) Episode(_ context.Context, id int64) (domain.Episode, error) {
	return findChild(t.l, t.l.series, func(r *seriesRec) []domain.Episode { return r.eps }, func(e domain.Episode) bool { return e.ID == id }, tv.ErrNotFound)
}

// EachSeries visits every series in id order.
func (t *TV) EachSeries(_ context.Context, fn func(domain.Series) error) error {
	return eachByID(t.l, t.l.series, func(r *seriesRec) domain.Series { return r.s }, seriesID, fn)
}

// Add adds a series with the catalogue's seasons and episodes, monitored
// unless Monitor is "none"; an existing TMDB id is returned unchanged.
func (t *TV) Add(ctx context.Context, req tv.AddRequest) (domain.Series, bool, error) {
	l := t.l
	l.mu.Lock()
	if l.down {
		l.mu.Unlock()
		return domain.Series{}, false, ErrMetadataDown
	}
	for _, r := range l.series {
		if r.s.TMDBID == req.TMDBID {
			l.mu.Unlock()
			return r.s, false, nil
		}
	}
	on := req.Monitor != "none"
	r := &seriesRec{s: domain.Series{ID: l.id(), TMDBID: req.TMDBID, Title: fmt.Sprintf("Series %d", req.TMDBID), Monitored: true,
		ProfileKey: cmp.Or(req.ProfileKey, l.profiles[domain.KindTV][0]), MonitorNew: domain.MonitorNew(cmp.Or(req.MonitorNew, "all")),
		Tags: slices.Clone(req.Tags)}}
	r.seasons, r.eps = t.structure(r.s.ID, l.tvMeta[req.TMDBID], on)
	l.series[r.s.ID] = r
	fed := l.write(ctx, "tv.add %d profile=%s monitor=%s monitorNew=%s search=%v", req.TMDBID, r.s.ProfileKey, req.Monitor, r.s.MonitorNew, req.SearchNow)
	l.mu.Unlock()
	l.emit(ctx, fed, domain.EvItemAdded, domain.KindTV, []domain.EventItem{r.s.EventItem()}, domain.ItemEventData{Origin: "user", Monitored: true})
	return r.s, true, nil
}

func (t *TV) structure(seriesID int64, meta map[int]int, on bool) ([]domain.Season, []domain.Episode) {
	var seasons []domain.Season
	var eps []domain.Episode
	for _, n := range sortedKeys(meta) {
		seasons = append(seasons, domain.Season{SeriesID: seriesID, Number: n, Monitored: on})
		for e := 1; e <= meta[n]; e++ {
			eps = append(eps, domain.Episode{ID: t.l.id(), SeriesID: seriesID, Season: n, Number: e, Monitored: on, InMetadata: true})
		}
	}
	return seasons, eps
}

func sortedKeys(m map[int]int) []int {
	var out []int
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// Update applies a series patch.
func (t *TV) Update(ctx context.Context, id int64, p tv.Patch) (domain.Series, error) {
	return update(ctx, t.l, t.l.series, id, tv.ErrNotFound, "tv.update", domain.KindTV, func(r *seriesRec) (domain.Series, domain.ItemEventData) {
		data := patch{p.Monitored, p.ProfileKey, p.MonitorNew, p.Tags}.apply(owned{&r.s.Monitored, &r.s.ProfileKey,
			func(v string) { r.s.MonitorNew = domain.MonitorNew(v) }, &r.s.Tags})
		return r.s, data
	})
}

// SetSeasonMonitored sets a season and every episode in it.
func (t *TV) SetSeasonMonitored(ctx context.Context, id int64, season int, monitored bool) error {
	l := t.l
	l.mu.Lock()
	r, err := t.rec(id)
	if err != nil {
		l.mu.Unlock()
		return err
	}
	found := false
	for i := range r.seasons {
		if r.seasons[i].Number == season {
			r.seasons[i].Monitored, found = monitored, true
		}
	}
	for i := range r.eps {
		if r.eps[i].Season == season {
			r.eps[i].Monitored = monitored
		}
	}
	if !found {
		l.mu.Unlock()
		return tv.ErrNotFound
	}
	fed := l.write(ctx, "tv.season %d S%02d monitored=%v", id, season, monitored)
	s := r.s
	l.mu.Unlock()
	l.emit(ctx, fed, domain.EvItemUpdated, domain.KindTV, []domain.EventItem{s.EventItem()}, domain.ItemEventData{Monitored: monitored, Changed: []string{"monitored"}})
	return nil
}

// SetEpisodesMonitored sets episodes' monitoring.
func (t *TV) SetEpisodesMonitored(ctx context.Context, ids []int64, monitored bool) (int, error) {
	l := t.l
	l.mu.Lock()
	n := 0
	var items []domain.EventItem
	for _, r := range l.series {
		for i := range r.eps {
			if slices.Contains(ids, r.eps[i].ID) {
				r.eps[i].Monitored = monitored
				items = append(items, r.eps[i].EventItem(r.s.Title))
				n++
			}
		}
	}
	fed := l.write(ctx, "tv.episodes %v monitored=%v", ids, monitored)
	l.mu.Unlock()
	l.emit(ctx, fed, domain.EvItemUpdated, domain.KindTV, items, domain.ItemEventData{Monitored: monitored, Changed: []string{"monitored"}})
	return n, nil
}

// Delete removes a series as its owner would and publishes item.deleted.
func (t *TV) Delete(ctx context.Context, id int64) {
	remove(ctx, t.l, t.l.series, id, "tv.delete", domain.KindTV, func(r *seriesRec) domain.EventItem { return r.s.EventItem() })
}

// ByTMDB finds a series.
func (t *TV) ByTMDB(tmdb int64) (domain.Series, bool) {
	return findValue(t.l, t.l.series, func(r *seriesRec) (domain.Series, bool) { return r.s, r.s.TMDBID == tmdb })
}

// ── music ──────────────────────────────────────────────────────────────────

// Music is the fake music service.
type Music struct{ l *Library }

// Artist returns an artist or music.ErrNotFound.
func (m *Music) Artist(_ context.Context, id int64) (domain.Artist, error) {
	return readRec(m.l, m.l.artists, id, music.ErrNotFound, func(r *artistRec) domain.Artist { return r.a })
}

// Album returns one album.
func (m *Music) Album(_ context.Context, id int64) (domain.Album, error) {
	return findChild(m.l, m.l.artists, func(r *artistRec) []domain.Album { return r.albums }, func(al domain.Album) bool { return al.ID == id }, music.ErrNotFound)
}

// Albums lists an artist's albums.
func (m *Music) Albums(_ context.Context, id int64) ([]domain.Album, error) {
	return readRec(m.l, m.l.artists, id, music.ErrNotFound, func(r *artistRec) []domain.Album { return slices.Clone(r.albums) })
}

// EachArtist visits every artist in id order.
func (m *Music) EachArtist(_ context.Context, fn func(domain.Artist) error) error {
	return eachByID(m.l, m.l.artists, func(r *artistRec) domain.Artist { return r.a }, artistID, fn)
}

// Add adds an artist with the catalogue's albums, monitored unless Monitor
// is "none"; an existing MBID is returned unchanged.
func (m *Music) Add(ctx context.Context, req music.AddRequest) (domain.Artist, bool, error) {
	l := m.l
	l.mu.Lock()
	if l.down {
		l.mu.Unlock()
		return domain.Artist{}, false, ErrMetadataDown
	}
	for _, r := range l.artists {
		if r.a.MBID == req.MBID {
			l.mu.Unlock()
			return r.a, false, nil
		}
	}
	r := &artistRec{a: domain.Artist{ID: l.id(), MBID: req.MBID, Name: "Artist " + req.MBID[:8], Monitored: true,
		ProfileKey: cmp.Or(req.ProfileKey, l.profiles[domain.KindMusic][0]), MonitorNew: domain.MonitorNewItems(cmp.Or(req.MonitorNew, "all")),
		Tags: slices.Clone(req.Tags)}}
	for _, mbid := range l.musicMeta[req.MBID] {
		r.albums = append(r.albums, domain.Album{ID: l.id(), ArtistID: r.a.ID, MBID: mbid, Title: "Album " + mbid[:8], Monitored: req.Monitor != "none"})
	}
	l.artists[r.a.ID] = r
	fed := l.write(ctx, "music.add %s profile=%s monitor=%s monitorNew=%s search=%v", req.MBID, r.a.ProfileKey, req.Monitor, r.a.MonitorNew, req.SearchNow)
	l.mu.Unlock()
	l.emit(ctx, fed, domain.EvItemAdded, domain.KindMusic, []domain.EventItem{r.a.EventItem()}, domain.ItemEventData{Origin: "user", Monitored: true})
	return r.a, true, nil
}

// Update applies an artist patch.
func (m *Music) Update(ctx context.Context, id int64, p music.Patch) (domain.Artist, error) {
	return update(ctx, m.l, m.l.artists, id, music.ErrNotFound, "music.update", domain.KindMusic, func(r *artistRec) (domain.Artist, domain.ItemEventData) {
		data := patch{p.Monitored, p.ProfileKey, p.MonitorNew, p.Tags}.apply(owned{&r.a.Monitored, &r.a.ProfileKey,
			func(v string) { r.a.MonitorNew = domain.MonitorNewItems(v) }, &r.a.Tags})
		return r.a, data
	})
}

// SetAlbumsMonitored sets albums' monitoring.
func (m *Music) SetAlbumsMonitored(ctx context.Context, ids []int64, monitored bool) (int, error) {
	n, fed, items := m.eachAlbum(ctx, ids, fmt.Sprintf("music.albums %v monitored=%v", ids, monitored), func(al *domain.Album) { al.Monitored = monitored })
	m.l.emit(ctx, fed, domain.EvItemUpdated, domain.KindMusic, items, domain.ItemEventData{Monitored: monitored, Changed: []string{"monitored"}})
	return n, nil
}

// SetEditionLock locks an album to an edition, or unlocks it with "".
func (m *Music) SetEditionLock(ctx context.Context, albumID int64, edition string) error {
	n, fed, items := m.eachAlbum(ctx, []int64{albumID}, fmt.Sprintf("music.edition %d %q", albumID, edition), func(al *domain.Album) {
		al.EditionLocked = edition != ""
		if edition != "" {
			al.EditionMBID = edition
		}
	})
	if n == 0 {
		return music.ErrNotFound
	}
	m.l.emit(ctx, fed, domain.EvItemUpdated, domain.KindMusic, items, domain.ItemEventData{Changed: []string{"edition"}})
	return nil
}

func (m *Music) eachAlbum(ctx context.Context, ids []int64, op string, fn func(*domain.Album)) (int, bool, []domain.EventItem) {
	l := m.l
	l.mu.Lock()
	defer l.mu.Unlock()
	n := 0
	var items []domain.EventItem
	for _, r := range l.artists {
		for i := range r.albums {
			if slices.Contains(ids, r.albums[i].ID) {
				fn(&r.albums[i])
				items = append(items, r.albums[i].EventItem(r.a.Name))
				n++
			}
		}
	}
	return n, l.write(ctx, "%s", op), items
}

// Refresh re-reads an artist's albums from the catalogue as a metadata
// refresh would: new albums arrive unmonitored with an item.updated of
// origin metadata.
func (m *Music) Refresh(ctx context.Context, id int64) {
	l := m.l
	l.mu.Lock()
	r := l.artists[id]
	for _, mbid := range l.musicMeta[r.a.MBID] {
		if !slices.ContainsFunc(r.albums, func(al domain.Album) bool { return al.MBID == mbid }) {
			r.albums = append(r.albums, domain.Album{ID: l.id(), ArtistID: id, MBID: mbid, Title: "Album " + mbid[:8]})
		}
	}
	a := r.a
	l.mu.Unlock()
	l.emit(ctx, false, domain.EvItemUpdated, domain.KindMusic, []domain.EventItem{a.EventItem()}, domain.ItemEventData{Origin: "metadata", Monitored: a.Monitored, Changed: []string{"albums"}})
}

// Delete removes an artist as its owner would and publishes item.deleted.
func (m *Music) Delete(ctx context.Context, id int64) {
	remove(ctx, m.l, m.l.artists, id, "music.delete", domain.KindMusic, func(r *artistRec) domain.EventItem { return r.a.EventItem() })
}

// ByMBID finds an artist.
func (m *Music) ByMBID(mbid string) (domain.Artist, bool) {
	return findValue(m.l, m.l.artists, func(r *artistRec) (domain.Artist, bool) { return r.a, r.a.MBID == mbid })
}

func movieID(m domain.Movie) int64   { return m.ID }
func seriesID(s domain.Series) int64 { return s.ID }
func artistID(a domain.Artist) int64 { return a.ID }
