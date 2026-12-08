// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/movies"
	"github.com/jrand0m/lootarr/internal/music"
	"github.com/jrand0m/lootarr/internal/tv"
)

// Fields are replicated settings by field name, each a compact JSON value.
type Fields map[string]json.RawMessage

// Projection is the replicated view of one library item: its key, its
// local id, and the values of its replicated fields. Present is false when
// the item is not in the library.
type Projection struct {
	Key     crdt.ItemKey
	LocalID int64
	Present bool
	Fields  Fields
	refs    map[string]int64 // child field → episode or album id, or season number
}

// errGone says a library item no longer exists.
var errGone = errors.New("not in the library")

// Field names.
const (
	fMonitored       = "monitored"
	fProfile         = "profile"
	fMinAvailability = "minAvailability"
	fMonitorNew      = "monitorNew"
	fTags            = "tags"
)

func seasonField(n int) string { return "season." + strconv.Itoa(n) + ".monitored" }

func episodeField(e domain.Episode) string { return "episode." + e.Code() + ".monitored" }

func albumField(mbid, what string) string { return "album." + mbid + "." + what }

// isChild reports whether a field belongs to a season, episode or album.
func isChild(field string) bool {
	return strings.HasPrefix(field, "season.") || strings.HasPrefix(field, "episode.") || strings.HasPrefix(field, "album.")
}

func jsonOf(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

func sortedTags(tags []string) json.RawMessage {
	out := append([]string{}, tags...)
	slices.Sort(out)
	return jsonOf(out)
}

func present(key crdt.ItemKey, id int64, f Fields) Projection {
	return Projection{Key: key, LocalID: id, Present: true, Fields: f, refs: map[string]int64{}}
}

func mustKeyFor(kind domain.MediaKind, id string) crdt.ItemKey {
	k, _ := crdt.KeyFor(kind, id)
	return k
}

func movieProjection(m domain.Movie) Projection {
	return present(mustKeyFor(domain.KindMovie, strconv.FormatInt(m.TMDBID, 10)), m.ID, Fields{
		fMonitored: jsonOf(m.Monitored), fProfile: jsonOf(m.ProfileKey), fMinAvailability: jsonOf(m.MinAvailability)})
}

func seriesProjection(s domain.Series, seasons []domain.Season, eps []domain.Episode) Projection {
	p := present(mustKeyFor(domain.KindTV, strconv.FormatInt(s.TMDBID, 10)), s.ID, Fields{
		fMonitored: jsonOf(s.Monitored), fProfile: jsonOf(s.ProfileKey), fMonitorNew: jsonOf(s.MonitorNew), fTags: sortedTags(s.Tags)})
	for _, se := range seasons {
		p.child(seasonField(se.Number), jsonOf(se.Monitored), int64(se.Number))
	}
	for _, e := range eps {
		p.child(episodeField(e), jsonOf(e.Monitored), e.ID)
	}
	return p
}

func artistProjection(a domain.Artist, albums []domain.Album) Projection {
	p := present(mustKeyFor(domain.KindMusic, a.MBID), a.ID, Fields{
		fMonitored: jsonOf(a.Monitored), fProfile: jsonOf(a.ProfileKey), fMonitorNew: jsonOf(a.MonitorNew), fTags: sortedTags(a.Tags)})
	for _, al := range albums {
		edition := ""
		if al.EditionLocked {
			edition = al.EditionMBID
		}
		p.child(albumField(al.MBID, "monitored"), jsonOf(al.Monitored), al.ID)
		p.child(albumField(al.MBID, "edition"), jsonOf(edition), al.ID)
	}
	return p
}

func (p Projection) child(field string, v json.RawMessage, ref int64) {
	p.Fields[field] = v
	p.refs[field] = ref
}

// Change is one field that differs from the baseline.
type Change struct {
	Field string
	Value json.RawMessage
}

// Diff lists, in field order, the fields of current that observed lacks or
// holds with another value. Fields gone from current are not changes: a
// child that disappeared from the local metadata is not a user's edit.
func Diff(observed, current Fields) []Change {
	var out []Change
	for _, f := range slices.Sorted(maps.Keys(current)) {
		if v, ok := observed[f]; !ok || !bytes.Equal(v, current[f]) {
			out = append(out, Change{Field: f, Value: current[f]})
		}
	}
	return out
}

// ApplyRules say how this node applies a kind's replicated items.
type ApplyRules struct {
	Mode    domain.KindMode
	Tags    []string              // apply only items with one of these tags; empty = all
	Profile func(key string) bool // whether a profile key exists here
	Default string                // the kind's default profile key
}

// Desired is what the library should hold for a replicated item.
type Desired struct {
	Present  bool
	Fields   Fields
	Fallback string // why the profile was replaced by the default
}

// Desire computes what this node's library should hold for a document, or
// false when the node does not apply it (kind disabled, tag filter). Tags
// travel for that filter and are never written to the library; a profile
// unknown here becomes the kind's default.
func Desire(it crdt.Item, r ApplyRules) (Desired, bool) {
	if r.Mode == domain.ModeDisabled || !tagged(it, r.Tags) {
		return Desired{}, false
	}
	want := Desired{Present: it.Present(), Fields: Fields{}}
	for f, reg := range it.Fields {
		if f != fTags {
			want.Fields[f] = reg.Value
		}
	}
	if p, ok := want.Fields[fProfile]; ok {
		want.Fallback = mapProfile(want.Fields, p, r)
	}
	return want, true
}

func tagged(it crdt.Item, filter []string) bool {
	if len(filter) == 0 {
		return true
	}
	var tags []string
	_ = json.Unmarshal(it.Fields[fTags].Value, &tags)
	return slices.ContainsFunc(tags, func(t string) bool { return slices.Contains(filter, t) })
}

func mapProfile(f Fields, value json.RawMessage, r ApplyRules) string {
	var key string
	_ = json.Unmarshal(value, &key)
	if r.Profile(key) {
		return ""
	}
	f[fProfile] = jsonOf(r.Default)
	return fmt.Sprintf("profile %s unknown here; using %s", key, r.Default)
}

// Plan splits the fields to write into changes the library can take now
// and pending ones for seasons, episodes or albums it does not have yet.
func Plan(want Desired, have Projection) (changes, pending Fields) {
	changes, pending = Fields{}, Fields{}
	for f, v := range want.Fields {
		cur, ok := have.Fields[f]
		switch {
		case ok && bytes.Equal(cur, v):
		case !ok && isChild(f):
			pending[f] = v
		default:
			changes[f] = v
		}
	}
	return changes, pending
}

// library is one kind's library as the federation sees it.
type library interface {
	// read projects one library item; errGone when it is not there.
	read(ctx context.Context, id int64) (Projection, error)
	// each projects every library item.
	each(ctx context.Context, fn func(Projection) error) error
	// owner maps an event's item (an episode, an album, or the item itself)
	// to the library item's id.
	owner(ctx context.Context, ref domain.ItemRef) (int64, bool)
	// add puts a replicated item into the library and projects it.
	add(ctx context.Context, key crdt.ItemKey, want Desired) (Projection, error)
	// write applies field changes and returns the values written; want is
	// the whole desired state, for writes that change more than they name.
	write(ctx context.Context, have Projection, changes, want Fields) (Fields, error)
}

// gone maps a kind's not-found error to errGone.
func gone(err, notFound error) error {
	if errors.Is(err, notFound) {
		return errGone
	}
	return err
}

type movieLib struct{ m Movies }

func (l movieLib) read(ctx context.Context, id int64) (Projection, error) {
	m, err := l.m.Get(ctx, id)
	if err != nil {
		return Projection{}, gone(err, movies.ErrNotFound)
	}
	return movieProjection(m), nil
}

func (l movieLib) each(ctx context.Context, fn func(Projection) error) error {
	return l.m.Each(ctx, func(m domain.Movie) error { return fn(movieProjection(m)) })
}

func (l movieLib) owner(_ context.Context, ref domain.ItemRef) (int64, bool) { return ref.ID, true }

type tvLib struct{ t TV }

func (l tvLib) read(ctx context.Context, id int64) (Projection, error) {
	s, err := l.t.Series(ctx, id)
	if err != nil {
		return Projection{}, gone(err, tv.ErrNotFound)
	}
	seasons, err := l.t.Seasons(ctx, id)
	if err != nil {
		return Projection{}, err
	}
	eps, err := l.t.Episodes(ctx, id)
	if err != nil {
		return Projection{}, err
	}
	return seriesProjection(s, seasons, eps), nil
}

func (l tvLib) each(ctx context.Context, fn func(Projection) error) error {
	return l.t.EachSeries(ctx, func(s domain.Series) error {
		p, err := l.read(ctx, s.ID)
		if err != nil {
			return err
		}
		return fn(p)
	})
}

func (l tvLib) owner(ctx context.Context, ref domain.ItemRef) (int64, bool) {
	if ref.Variant == domain.VariantSeries {
		return ref.ID, true
	}
	e, err := l.t.Episode(ctx, ref.ID)
	return e.SeriesID, err == nil
}

type musicLib struct{ m Music }

func (l musicLib) read(ctx context.Context, id int64) (Projection, error) {
	a, err := l.m.Artist(ctx, id)
	if err != nil {
		return Projection{}, gone(err, music.ErrNotFound)
	}
	albums, err := l.m.Albums(ctx, id)
	if err != nil {
		return Projection{}, err
	}
	return artistProjection(a, albums), nil
}

func (l musicLib) each(ctx context.Context, fn func(Projection) error) error {
	return l.m.EachArtist(ctx, func(a domain.Artist) error {
		p, err := l.read(ctx, a.ID)
		if err != nil {
			return err
		}
		return fn(p)
	})
}

func (l musicLib) owner(ctx context.Context, ref domain.ItemRef) (int64, bool) {
	if ref.Variant == domain.VariantArtist {
		return ref.ID, true
	}
	al, err := l.m.Album(ctx, ref.ID)
	return al.ArtistID, err == nil
}
