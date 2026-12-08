// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package migrate

import (
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/store"
)

func TestPathsBodyParsesEachSourceOnce(t *testing.T) {
	eps, _, err := pathsBody{Sources: []sourceBody{{App: "radarr", URL: "http://h:7878", APIKey: NewSecret("k")}}}.parse(nil)
	if err != nil || len(eps) != 1 || eps[0].App != Radarr {
		t.Fatalf("%v %+v", err, eps)
	}
}

func movieRun(st State, movies ...SrcMovie) []Entry {
	s := Snapshot{Source: SourceInfo{App: Radarr, Instance: "r1"}, Movies: movies}
	if st.Stat == nil {
		st.Stat = func(string) (int64, bool) { return 0, false }
	}
	b := newBuilder([]Snapshot{s}, st, Options{})
	b.library(s)
	return b.entries
}

func find(entries []Entry, id string) (Entry, bool) {
	for _, e := range entries {
		if e.ID == id {
			return e, true
		}
	}
	return Entry{}, false
}

func TestMovieWithoutTMDBIsUnsupported(t *testing.T) {
	es := movieRun(State{}, SrcMovie{ID: 1, Title: "No id"}, SrcMovie{ID: 2, TMDB: 1, Title: "Id one"})
	if e, _ := find(es, "radarr:movie:1"); e.Outcome != OutUnsupported {
		t.Errorf("no TMDB: %s", e.Outcome)
	}
	if e, _ := find(es, "radarr:movie:2"); e.Outcome != OutCreate {
		t.Errorf("TMDB 1: %s (%s)", e.Outcome, e.Reason)
	}
}

// Only library objects of this source and instance that the run did not see
// are reported as removed at the source.
func TestRemovedOnlyNamesUnseenLibraryObjectsOfThisSource(t *testing.T) {
	key := func(app, inst, typ, id string) store.ProvenanceKey {
		return store.ProvenanceKey{App: app, Instance: inst, ObjectType: typ, ObjectID: id}
	}
	prov := map[store.ProvenanceKey]store.Provenance{}
	for _, k := range []store.ProvenanceKey{
		key("radarr", "r1", "movie", "1"),     // seen this run
		key("radarr", "r1", "movie", "9"),     // gone at the source
		key("sonarr", "r1", "movie", "8"),     // other app
		key("radarr", "r2", "movie", "7"),     // other instance
		key("radarr", "r1", "moviefile", "6"), // not a library object
	} {
		prov[k] = store.Provenance{Key: k, TargetID: 1}
	}
	cur := map[store.ProvenanceKey]string{key("radarr", "r1", "movie", "1"): "x"}
	es := movieRun(State{Prov: prov, Current: cur}, SrcMovie{ID: 1, TMDB: 5, Title: "Seen"})
	var removed []string
	for _, e := range es {
		if strings.HasPrefix(e.Reason, "removed at source") {
			removed = append(removed, e.ID)
		}
	}
	if len(removed) != 1 || removed[0] != "radarr:movie:9" {
		t.Fatalf("removed %v", removed)
	}
}

func TestArtistFilesPlaceOnlyFilesOnAlbumsWithAnID(t *testing.T) {
	s := Snapshot{Source: SourceInfo{App: Lidarr, Instance: "l1"}}
	st := State{Stat: func(string) (int64, bool) { return 10, true }}
	b := newBuilder([]Snapshot{s}, st, Options{})
	a := SrcArtist{Albums: []SrcAlbum{
		{MBID: "al", Tracks: []SrcTrack{{Medium: 1, Number: 1, FileID: 1}}},
		{Tracks: []SrcTrack{{Medium: 1, Number: 1, FileID: 2}}},
	}, Files: []SrcTrackFile{
		{SrcFile: SrcFile{ID: 1, Path: "/m/a.flac", Size: 10, Quality: "FLAC"}},
		{SrcFile: SrcFile{ID: 2, Path: "/m/b.flac", Size: 10, Quality: "FLAC"}},
	}}
	out := b.artistFiles(s, a, Entry{Outcome: OutCreate})
	if len(out) != 1 || len(out["al"]) != 1 || out["al"][0].File.Path != "/m/a.flac" {
		t.Fatalf("adopted %+v", out)
	}
	if e, ok := find(b.entries, "lidarr:trackfile:2"); !ok || e.Outcome != OutSkip {
		t.Errorf("file on an album without an id: %+v", e)
	}
}

func TestMetaProfileNotesASingleOtherStatus(t *testing.T) {
	m := mapMetaProfile(SrcMetaProfile{Primary: []string{"album"}, Secondary: []string{"studio"}, Statuses: []string{"promotion"}})
	if m.Exact || !strings.Contains(m.Reason, "does not filter by release status") {
		t.Fatalf("%+v", m)
	}
}
