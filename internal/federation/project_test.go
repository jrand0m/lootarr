// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
)

const (
	artistMB = "0a1b2c3d-0000-4000-8000-000000000001"
	albumA   = "0a1b2c3d-0000-4000-8000-0000000000aa"
	albumB   = "0a1b2c3d-0000-4000-8000-0000000000bb"
	editionX = "0a1b2c3d-0000-4000-8000-0000000000ee"
)

func fieldsText(f Fields) string {
	b, _ := json.Marshal(f)
	return string(b)
}

func TestMovieProjection(t *testing.T) {
	p := movieProjection(domain.Movie{ID: 7, TMDBID: 603, Monitored: true, ProfileKey: "hd1080p", MinAvailability: "released"})
	if p.Key.String() != "movie:tmdb:603" || p.LocalID != 7 || !p.Present {
		t.Fatalf("%+v", p)
	}
	if got := fieldsText(p.Fields); got != `{"minAvailability":"released","monitored":true,"profile":"hd1080p"}` {
		t.Fatal(got)
	}
}

func TestSeriesProjectionCarriesSeasonsAndEpisodes(t *testing.T) {
	s := domain.Series{ID: 3, TMDBID: 1399, Monitored: true, ProfileKey: "hd", MonitorNew: "all", Tags: []string{"b", "a"}}
	seasons := []domain.Season{{SeriesID: 3, Number: 1, Monitored: true}, {SeriesID: 3, Number: 2}}
	eps := []domain.Episode{{ID: 30, SeriesID: 3, Season: 1, Number: 2, Monitored: true}, {ID: 31, SeriesID: 3, Season: 2, Number: 10}}
	p := seriesProjection(s, seasons, eps)
	want := `{"episode.S01E02.monitored":true,"episode.S02E10.monitored":false,"monitorNew":"all","monitored":true,` +
		`"profile":"hd","season.1.monitored":true,"season.2.monitored":false,"tags":["a","b"]}`
	if p.Key.String() != "tv:tmdb:1399" || p.LocalID != 3 || fieldsText(p.Fields) != want {
		t.Fatalf("%s %+v", fieldsText(p.Fields), p)
	}
	if p.refs["episode.S01E02.monitored"] != 30 || p.refs["season.2.monitored"] != 2 {
		t.Fatalf("refs %v", p.refs)
	}
}

func TestArtistProjectionCarriesAlbumsAndEditionLocks(t *testing.T) {
	a := domain.Artist{ID: 9, MBID: artistMB, Monitored: false, ProfileKey: "standard", MonitorNew: "new"}
	albums := []domain.Album{
		{ID: 90, ArtistID: 9, MBID: albumA, Monitored: true, EditionMBID: editionX, EditionLocked: true},
		{ID: 91, ArtistID: 9, MBID: albumB, EditionMBID: editionX},
	}
	p := artistProjection(a, albums)
	want := `{"album.` + albumA + `.edition":"` + editionX + `","album.` + albumA + `.monitored":true,` +
		`"album.` + albumB + `.edition":"","album.` + albumB + `.monitored":false,` +
		`"monitorNew":"new","monitored":false,"profile":"standard","tags":[]}`
	if p.Key.String() != "music:mb:"+artistMB || fieldsText(p.Fields) != want {
		t.Fatalf("%s", fieldsText(p.Fields))
	}
	if p.refs["album."+albumB+".edition"] != 91 {
		t.Fatalf("refs %v", p.refs)
	}
}

func TestDiffListsChangedAndNewFieldsInOrder(t *testing.T) {
	observed := Fields{"monitored": raw("true"), "profile": raw(`"hd"`), "season.1.monitored": raw("true")}
	current := Fields{"monitored": raw("false"), "profile": raw(`"hd"`), "season.2.monitored": raw("true")}
	got := Diff(observed, current)
	want := []Change{{"monitored", raw("false")}, {"season.2.monitored", raw("true")}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%v", got)
	}
	if Diff(current, current) != nil {
		t.Fatal("no change expected")
	}
}

func raw(s string) json.RawMessage { return json.RawMessage(s) }

// doc builds a document with the given registers.
func doc(t *testing.T, key string, present bool, fields map[string]string) crdt.Item {
	t.Helper()
	k := mustKey(t, key)
	w := remoteWriter("ee", 1_700_000_000_000)
	it := crdt.NewItem(k)
	if present {
		it = crdt.Join(it, nil, w.Add(k).Item)
	}
	for f, v := range fields {
		it = crdt.Join(it, nil, mustSet(t, w, k, f, v).Item)
	}
	return it
}

func knownProfiles(keys ...string) ApplyRules {
	return ApplyRules{Mode: domain.ModeActive, Default: "standard", Profile: func(k string) bool {
		for _, x := range keys {
			if x == k {
				return true
			}
		}
		return false
	}}
}

func TestDesireMapsAKnownProfile(t *testing.T) {
	it := doc(t, "music:mb:"+artistMB, true, map[string]string{"profile": `"lossless"`, "monitored": "true", "tags": `["x"]`})
	want, ok := Desire(it, knownProfiles("lossless"))
	if !ok || !want.Present || want.Fallback != "" {
		t.Fatalf("%+v %v", want, ok)
	}
	if fieldsText(want.Fields) != `{"monitored":true,"profile":"lossless"}` {
		t.Fatalf("tags are not applied; got %s", fieldsText(want.Fields))
	}
}

func TestDesireFallsBackToTheKindDefaultProfile(t *testing.T) {
	it := doc(t, "music:mb:"+artistMB, true, map[string]string{"profile": `"lossless"`})
	want, ok := Desire(it, knownProfiles("standard"))
	if !ok || string(want.Fields["profile"]) != `"standard"` {
		t.Fatalf("%+v", want)
	}
	if want.Fallback != "profile lossless unknown here; using standard" {
		t.Fatalf("fallback %q", want.Fallback)
	}
}

func TestDesireOfARemovedItemIsAbsent(t *testing.T) {
	it := doc(t, "movie:tmdb:603", false, map[string]string{"monitored": "true"})
	if want, ok := Desire(it, knownProfiles()); !ok || want.Present {
		t.Fatalf("%+v", want)
	}
}

func TestDesireSkipsADisabledKind(t *testing.T) {
	r := knownProfiles()
	r.Mode = domain.ModeDisabled
	if _, ok := Desire(doc(t, "movie:tmdb:603", true, nil), r); ok {
		t.Fatal("disabled kind applied")
	}
	r.Mode = domain.ModeShadow
	if _, ok := Desire(doc(t, "movie:tmdb:603", true, nil), r); !ok {
		t.Fatal("shadow kind still applies library state")
	}
}

func TestDesireHonoursTheApplyTagFilter(t *testing.T) {
	r := knownProfiles()
	r.Tags = []string{"shared", "kids"}
	tagged := doc(t, "tv:tmdb:1399", true, map[string]string{"tags": `["kids"]`})
	other := doc(t, "tv:tmdb:1400", true, map[string]string{"tags": `["mine"]`})
	untagged := doc(t, "tv:tmdb:1401", true, nil)
	if _, ok := Desire(tagged, r); !ok {
		t.Fatal("tagged item skipped")
	}
	for _, it := range []crdt.Item{other, untagged} {
		if _, ok := Desire(it, r); ok {
			t.Fatalf("%s applied despite the tag filter", it.Key)
		}
	}
}

func TestPlanKeepsFieldsOfMissingChildrenPending(t *testing.T) {
	want := Desired{Present: true, Fields: Fields{"monitored": raw("true"), "profile": raw(`"hd"`),
		"album." + albumA + ".monitored": raw("true"), "album." + albumB + ".monitored": raw("false"), "episode.S01E01.monitored": raw("true")}}
	have := Projection{Present: true, Fields: Fields{"monitored": raw("false"), "profile": raw(`"hd"`),
		"album." + albumA + ".monitored": raw("false")}}
	changes, pending := Plan(want, have)
	if fieldsText(changes) != `{"album.`+albumA+`.monitored":true,"monitored":true}` {
		t.Fatalf("changes %s", fieldsText(changes))
	}
	if fieldsText(pending) != `{"album.`+albumB+`.monitored":false,"episode.S01E01.monitored":true}` {
		t.Fatalf("pending %s", fieldsText(pending))
	}
}

func TestChildFieldNames(t *testing.T) {
	for f, child := range map[string]bool{"monitored": false, "profile": false, "tags": false, "season.1.monitored": true,
		"episode.S01E02.monitored": true, "album.x.edition": true} {
		if isChild(f) != child {
			t.Errorf("%s: %v", f, !child)
		}
	}
	if !strings.HasPrefix(seasonField(3), "season.3.") || episodeField(domain.Episode{Season: 1, Number: 2}) != "episode.S01E02.monitored" {
		t.Fatal(seasonField(3))
	}
}
