// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package lifecycle_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/lifecycle"
)

// tor builds a torrent: no states = not grabbed.
func tor(id, size int64, p lifecycle.Phase, v lifecycle.Verdict, files []fv, states ...domain.DownloadState) lifecycle.Torrent {
	t := lifecycle.Torrent{
		Record:  lifecycle.Record{ID: id, Name: "t", Category: "tv", SavePath: "/downloads", Size: size, Phase: p, CompletedOn: at(limit)},
		Verdict: v,
		Files:   files,
	}
	for i, st := range states {
		t.Downloads = append(t.Downloads, dl(id*10+int64(i), st))
	}
	return t
}

func member(t lifecycle.Torrent, removable bool, why string, del, keep int) lifecycle.Member {
	return lifecycle.Member{
		TorrentID: t.ID, Name: t.Name, Size: t.Size, Phase: t.Phase, Verdict: t.Verdict,
		Removable: removable, Why: why, Delete: del, Keep: keep,
	}
}

func TestGroups(t *testing.T) {
	const (
		stopped  = lifecycle.PhaseStopped
		inLib    = lifecycle.VerdictInLibrary
		imported = domain.StateImported
		why      = "checking files"
	)
	copyFile := []fv{media("a.mkv", copied)}

	t1 := tor(1, 100, stopped, inLib, copyFile, imported)
	t2 := tor(2, 300, lifecycle.PhaseSeedQueued, inLib, copyFile, imported, imported)
	t3 := tor(3, 200, stopped, lifecycle.VerdictOnlyCopy, []fv{media("a.mkv", none)}, imported)
	t4 := tor(4, 50, stopped, lifecycle.VerdictNone, nil, imported)
	t5 := tor(5, 1000, lifecycle.PhaseSeeding, inLib, copyFile, imported)
	t6 := tor(6, 400, lifecycle.PhaseStalled, lifecycle.VerdictOnlyCopy, []fv{media("a.mkv", none), media("b.mkv", shared)}, domain.StateFailed)
	t7 := tor(7, 10, lifecycle.PhaseSeeding, lifecycle.VerdictChecking, []fv{media("a.mkv", checking)}, domain.StateRemoved, imported)
	t8 := tor(8, 150, lifecycle.PhaseSeeding, inLib, copyFile, imported)
	t8.Outdone = true
	t9 := tor(9, 9000, stopped, inLib, copyFile, imported)
	t9.Category = "lan"
	t10 := tor(10, 9000, stopped, inLib, copyFile, imported)
	t10.Downloads[0].Held = true
	t11 := tor(11, 20, lifecycle.PhaseStalled, lifecycle.VerdictUnknown, []fv{media("a.mkv", missing)})
	t12 := tor(12, 5, lifecycle.PhaseNoMetadata, lifecycle.VerdictNone, nil)
	t13 := tor(13, 500, lifecycle.PhaseSeeding, inLib, copyFile)
	t14 := tor(14, 60, stopped, lifecycle.VerdictUnknown, []fv{media("a.mkv", missing)})
	t15 := tor(15, 9000, lifecycle.PhaseDownloading, lifecycle.VerdictNone, nil)
	t16 := tor(16, 9000, lifecycle.PhaseDownloading, lifecycle.VerdictNone, nil, domain.StateDownloading)
	t17 := tor(17, 9000, lifecycle.PhaseSeedQueued, inLib, copyFile, imported)
	t17.CompletedOn = at(limit - time.Nanosecond)
	t18 := tor(18, 100, stopped, inLib, copyFile, imported)
	t18.Outdone = true
	t19 := tor(19, 9000, stopped, inLib, copyFile, imported)
	t19.Category = "lan"
	t19.Downloads[0].Held = true

	s := settings()
	s.AutoRemove = false // the cleanup ignores automatic removal
	got := lifecycle.Groups(
		[]lifecycle.Torrent{t18, t2, t3, t4, t5, t6, t7, t8, t9, t10, t11, t12, t13, t14, t15, t16, t17, t1, t19},
		s, []string{"/media/tv"}, now)

	waiting := member(t2, true, "", 1, 0)
	waiting.Waiting = true
	want := lifecycle.Cleanup{
		Groups: []lifecycle.Group{
			{
				Key: lifecycle.GroupImportedStopped, Count: 5, Size: 750, Removable: 3, RemovableSize: 500, Kept: 2,
				Members: []lifecycle.Member{
					waiting,
					member(t3, false, reasonOnlyCopy, 0, 1),
					member(t1, true, "", 1, 0),
					member(t18, true, "", 1, 0),
					member(t4, false, why, 0, 0),
				},
			},
			{
				Key: lifecycle.GroupGivenUp, Count: 3, Size: 560, Removable: 2, RemovableSize: 550, Kept: 1,
				Members: []lifecycle.Member{
					member(t6, true, "", 1, 1),
					member(t8, true, "", 1, 0),
					member(t7, false, why, 1, 0),
				},
			},
			{
				Key: lifecycle.GroupStuckUntracked, Count: 2, Size: 25, Removable: 1, RemovableSize: 20, Kept: 1,
				Members: []lifecycle.Member{
					member(t11, true, "", 0, 0),
					member(t12, false, why, 0, 0),
				},
			},
			{
				Key: lifecycle.GroupFinishedUntracked, Count: 2, Size: 560, Removable: 1, RemovableSize: 500, Kept: 1,
				Members: []lifecycle.Member{
					member(t13, true, "", 1, 0),
					member(t14, false, reasonUnknown, 0, 1),
				},
			},
		},
		KeptSeeding: 2,
		Held:        1,
		Checking:    3,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Groups =\n%+v\nwant\n%+v", got, want)
	}
}

func TestGroupsEmpty(t *testing.T) {
	got := lifecycle.Groups(nil, settings(), nil, now)
	keys := []lifecycle.GroupKey{lifecycle.GroupImportedStopped, lifecycle.GroupGivenUp, lifecycle.GroupStuckUntracked, lifecycle.GroupFinishedUntracked}
	if len(got.Groups) != len(keys) {
		t.Fatalf("Groups = %d groups, want %d", len(got.Groups), len(keys))
	}
	for i, g := range got.Groups {
		want := lifecycle.Group{Key: keys[i], Members: []lifecycle.Member{}}
		if !reflect.DeepEqual(g, want) {
			t.Errorf("group %d = %+v, want %+v", i, g, want)
		}
	}
	if got.KeptSeeding != 0 || got.Held != 0 || got.Checking != 0 {
		t.Errorf("counts = %+v, want zero", got)
	}
}

func TestGroupsFileUnderRootNeverDeleted(t *testing.T) {
	under := tor(1, 10, lifecycle.PhaseSeeding, lifecycle.VerdictInLibrary, []fv{media("tv/a.mkv", copied), extra("tv/a.nfo", none)})
	under.SavePath = "/media"
	got := lifecycle.Groups([]lifecycle.Torrent{under}, settings(), []string{"/media/tv"}, now)
	want := []lifecycle.Member{member(under, true, "", 0, 2)}
	if m := got.Groups[3].Members; !reflect.DeepEqual(m, want) {
		t.Fatalf("members = %+v, want %+v", m, want)
	}
}
