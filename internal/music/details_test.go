// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package music

import (
	"context"
	"errors"
	"testing"

	"github.com/jrand0m/lootarr/internal/plugin"
)

// groupMeta answers release groups on their own.
type groupMeta struct {
	*fakeMeta
	asked []string
}

func (m *groupMeta) ReleaseGroup(_ context.Context, mbid string) (plugin.AlbumRecord, error) {
	m.asked = append(m.asked, mbid)
	if mbid != "g1" {
		return plugin.AlbumRecord{}, plugin.ErrNotFound
	}
	return plugin.AlbumRecord{MBID: "g1", Title: "First Album", Genres: []string{"rock"}, Rating: 4.5, Votes: 3}, nil
}

func TestAlbumInfoFromTheReleaseGroupWithTheStandardEditionsTracks(t *testing.T) {
	f := newFixture(t)
	f.meta.releases["g1"] = []plugin.ReleaseRecord{rel("r1", "official", "CD", date(2020, 1), 12), rel("r2", "official", "CD", date(2021, 1), 10),
		rel("r3", "bootleg", "CD", date(2020, 1), 4)}
	m := &groupMeta{fakeMeta: f.meta}
	f.svc.d.Metadata = func() (plugin.MusicMetadata, bool) { return m, true }
	got, err := f.svc.AlbumInfo(context.Background(), "a1", "g1")
	if err != nil || got.Rating != 4.5 || got.Genres[0] != "rock" || got.TrackCount != 10 || len(m.asked) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := f.svc.AlbumInfo(context.Background(), "a1", "nope"); !errors.Is(err, plugin.ErrNotFound) {
		t.Errorf("missing group: %v", err)
	}
}

func TestAlbumInfoFallsBackToTheDiscography(t *testing.T) {
	f := newFixture(t)
	got, err := f.svc.AlbumInfo(context.Background(), "a1", "g1")
	if err != nil || got.Title != "First Album" || got.TrackCount != 3 {
		t.Fatalf("%+v %v", got, err)
	}
	got, err = f.svc.AlbumInfo(context.Background(), "a1", "g3")
	if err != nil || got.Title != "Next" || got.TrackCount != 0 {
		t.Fatalf("no editions yet: %+v %v", got, err)
	}
	if _, err := f.svc.AlbumInfo(context.Background(), "a1", "g9"); !errors.Is(err, plugin.ErrNotFound) {
		t.Errorf("unknown album: %v", err)
	}
	f.meta.err = errors.New("down")
	if _, err := f.svc.AlbumInfo(context.Background(), "a1", "g1"); err == nil {
		t.Error("provider error swallowed")
	}
}

func TestAlbumInfoNeedsMetadata(t *testing.T) {
	f := newFixture(t)
	f.svc.d.Metadata = func() (plugin.MusicMetadata, bool) { return nil, false }
	if _, err := f.svc.AlbumInfo(context.Background(), "a1", "g1"); !errors.Is(err, ErrNoMetadata) {
		t.Errorf("%v", err)
	}
}

func TestStandardTrackCount(t *testing.T) {
	for _, c := range []struct {
		rels []plugin.ReleaseRecord
		want int
	}{
		{nil, 0},
		{[]plugin.ReleaseRecord{rel("a", "bootleg", "CD", nil, 7), rel("b", "promotion", "CD", nil, 5)}, 5},
		{[]plugin.ReleaseRecord{rel("a", "official", "CD", nil, 14), rel("b", "bootleg", "CD", nil, 2), rel("c", "official", "CD", nil, 11)}, 11},
	} {
		if got := standardTrackCount(c.rels); got != c.want {
			t.Errorf("%d, want %d", got, c.want)
		}
	}
}
