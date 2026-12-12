// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package lifecycle

import (
	"cmp"
	"slices"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

// GroupKey names a group of the one-time cleanup.
type GroupKey string

const (
	GroupImportedStopped   GroupKey = "imported-stopped"
	GroupGivenUp           GroupKey = "given-up"
	GroupStuckUntracked    GroupKey = "stuck-untracked"
	GroupFinishedUntracked GroupKey = "finished-untracked"
)

// groupKeys is the order the cleanup lists its groups in.
var groupKeys = []GroupKey{GroupImportedStopped, GroupGivenUp, GroupStuckUntracked, GroupFinishedUntracked}

// Member is one torrent of a cleanup group.
type Member struct {
	TorrentID    int64
	Name         string
	Size         int64
	Phase        Phase
	Verdict      Verdict
	Removable    bool
	Why          string // why it stays, when not removable
	Delete, Keep int    // files deleted and kept on removal
	Waiting      bool   // imported and waiting for a seeding slot past the limit
}

// Group is one group of the cleanup with its totals.
type Group struct {
	Key           GroupKey
	Count         int
	Size          int64
	Removable     int
	RemovableSize int64
	Kept          int
	Members       []Member // largest first
}

// Cleanup is the one-time cleanup's view of the torrents a client lists.
type Cleanup struct {
	Groups      []Group // always all four, in groupKeys order
	KeptSeeding int     // torrents in a keep-seeding category
	Held        int     // torrents with a held download
	Checking    int     // members whose identity check has no verdict yet
}

// placement is where a torrent goes in the cleanup.
type placement struct {
	key     GroupKey
	givenUp bool // dispose as given up
	waiting bool
}

// Groups sorts the torrents a client lists into the cleanup's groups. It
// ignores automatic removal; keep-seeding categories and held downloads are
// only counted. A torrent lootarr grabbed is in imported-stopped when every
// download is imported and the client is done with it, else in given-up
// when a download failed or was removed or later downloads outdid it. One
// lootarr did not grab is stuck-untracked when stuck and finished-untracked
// when finished. Given-up and stuck torrents are removable once checked;
// the others only when the library holds their media.
func Groups(ts []Torrent, s ClientSettings, roots []string, now time.Time) Cleanup {
	c := Cleanup{Groups: make([]Group, len(groupKeys))}
	for i, k := range groupKeys {
		c.Groups[i] = Group{Key: k, Members: []Member{}}
	}
	for _, t := range ts {
		switch {
		case keptSeeding(t, s):
			c.KeptSeeding++
		case held(t):
			c.Held++
		default:
			c.place(t, s, roots, now)
		}
	}
	for i := range c.Groups {
		c.Groups[i].finish()
	}
	return c
}

func (c *Cleanup) place(t Torrent, s ClientSettings, roots []string, now time.Time) {
	p, ok := placeOf(t, s, now)
	if !ok {
		return
	}
	d := Dispose(t.Files, p.givenUp, roots, t.SavePath)
	m := Member{
		TorrentID: t.ID, Name: t.Name, Size: t.Size, Phase: t.Phase, Verdict: t.Verdict,
		Removable: !pending(t.Verdict) && d.Mode != ModeKeep, Why: d.Why,
		Delete: len(d.Delete), Keep: len(d.Kept), Waiting: p.waiting,
	}
	if pending(t.Verdict) {
		m.Why = keepReasons[t.Verdict]
		c.Checking++
	}
	c.Groups[slices.Index(groupKeys, p.key)].add(m)
}

func placeOf(t Torrent, s ClientSettings, now time.Time) (placement, bool) {
	if len(t.Downloads) == 0 {
		return untracked(t.Phase)
	}
	if d, done := finished(t.Record, s, now); done && every(t.Downloads, domain.StateImported) {
		return placement{key: GroupImportedStopped, waiting: d.Cause == CauseSeedQueueExpired}, true
	}
	gaveUp := t.Outdone || slices.ContainsFunc(t.Downloads, func(d DownloadView) bool {
		return d.State == domain.StateFailed || d.State == domain.StateRemoved
	})
	return placement{key: GroupGivenUp, givenUp: true}, gaveUp
}

func untracked(p Phase) (placement, bool) {
	switch {
	case p.Stuck():
		return placement{key: GroupStuckUntracked, givenUp: true}, true
	case p.Finished():
		return placement{key: GroupFinishedUntracked}, true
	}
	return placement{}, false
}

func (g *Group) add(m Member) {
	g.Count++
	g.Size += m.Size
	if m.Removable {
		g.Removable++
		g.RemovableSize += m.Size
	}
	g.Members = append(g.Members, m)
}

// finish works out the kept count and orders members largest first.
func (g *Group) finish() {
	g.Kept = g.Count - g.Removable
	slices.SortFunc(g.Members, func(a, b Member) int {
		return cmp.Or(cmp.Compare(b.Size, a.Size), cmp.Compare(a.TorrentID, b.TorrentID))
	})
}
