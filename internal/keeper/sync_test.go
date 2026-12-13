// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package keeper

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/lifecycle"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
)

// fourTorrents lists lootarr's torrent, two added by hand (one private) and
// one still waiting for its metadata.
func fourTorrents(e *env) (mine, hand, private, nometa torrent, latest store.StoredDownload) {
	mine = e.addTorrent("Mine", plugin.SeedActive, map[string]string{"Mine/a.mkv": "aaaa", "Mine/a.nfo": "n"})
	hand = e.addTorrent("Hand", plugin.SeedStopped, map[string]string{"Hand/b.mkv": "bbbb"})
	private = e.addTorrent("Private", plugin.SeedQueued, map[string]string{"Private/c.mkv": "cccc"})
	nometa = e.addTorrent("NoMeta", plugin.SeedNone, map[string]string{"NoMeta/d.mkv": "dd"})
	e.client.snaps[2].Private = true
	e.client.snaps[3].NoMetadata, e.client.snaps[3].Magnet = true, "magnet:?xt=urn:btih:"+strings.ToUpper(nometa.hash)
	e.download(mine, domain.StateFailed, domain.KindMovie)
	latest = e.download(mine, domain.StateDownloading, domain.KindMovie)
	return
}

func TestFirstSyncArchivesEveryTorrent(t *testing.T) {
	e := newEnv(t)
	mine, hand, private, nometa, latest := fourTorrents(e)
	e.sync()

	m := e.record(mine)
	if m.DownloadID != latest.ID || m.Name != "Mine" || m.Category != "movies" || m.Size != 100 || m.SavePath != e.save ||
		m.Phase != lifecycle.PhaseSeeding || m.CompletedOn == nil || !m.InClient {
		t.Fatalf("lootarr's torrent: %+v", m)
	}
	if !slices.Equal(m.Trackers, []string{"http://tracker.example:80"}) || !strings.HasPrefix(m.Magnet, "magnet:?xt=urn:btih:"+mine.hash) {
		t.Fatalf("magnet and tracker origins: %q %v", m.Magnet, m.Trackers)
	}
	if m.Metadata != store.MetaStored || len(m.Files) != 2 || m.Files[0].Path != "Mine/a.mkv" {
		t.Fatalf("metadata and files: %s %+v", m.Metadata, m.Files)
	}
	if h := e.record(hand); h.DownloadID != 0 || h.Phase != lifecycle.PhaseStopped || h.Metadata != store.MetaStored {
		t.Fatalf("a torrent added by hand: %+v", h)
	}
	if p := e.record(private); !p.Private || p.Phase != lifecycle.PhaseSeedQueued || !strings.HasPrefix(p.Magnet, "magnet:") {
		t.Fatalf("a private torrent is kept, sealed in the store and read back plain: %+v", p)
	}
	if n := e.record(nometa); n.Metadata != store.MetaNone || n.Phase != lifecycle.PhaseNoMetadata {
		t.Fatalf("a torrent without metadata is archived without an export: %+v", n)
	}
	if slices.Contains(e.client.exported, nometa.hash) || len(e.client.exported) != 3 {
		t.Fatalf("exports: %v", e.client.exported)
	}
	v := e.svc.Lifecycle(e.ctx, "qb")
	if !v.Supported || !v.Backfilled || v.Archived != 4 || v.LastSync == nil || v.LastError != "" {
		t.Fatalf("health: %+v", v)
	}
}

func TestASecondSyncWritesNothingNew(t *testing.T) {
	e := newEnv(t)
	fourTorrents(e)
	e.sync()
	first, _ := e.st.Torrents().ByClient(e.ctx, "qb")
	exports := len(e.client.exported)
	e.now = e.now.Add(time.Minute)
	e.sync()
	second, _ := e.st.Torrents().ByClient(e.ctx, "qb")
	if len(e.client.exported) != exports || len(second) != len(first) {
		t.Fatalf("exports %d → %d, records %d → %d", exports, len(e.client.exported), len(first), len(second))
	}
	for i := range first {
		a, b := first[i], second[i]
		if a.ID != b.ID || a.DownloadID != b.DownloadID || a.Metadata != b.Metadata || !a.FirstSeen.Equal(b.FirstSeen) {
			t.Fatalf("record changed: %+v → %+v", a, b)
		}
	}
}

func TestExportsArePacedOldestFirst(t *testing.T) {
	e := newEnv(t)
	e.cfg.ExportsPerRun = 1
	var trs []torrent
	for _, n := range []string{"One", "Two", "Three"} {
		trs = append(trs, e.addTorrent(n, plugin.SeedActive, map[string]string{n + "/x.mkv": "x"}))
	}
	waiting := e.addTorrent("Waiting", plugin.SeedNone, nil)
	e.client.snaps[3].NoMetadata = true
	// the torrent without metadata is the oldest: it must not hold up the rest
	e.client.snaps = append(e.client.snaps[3:], e.client.snaps[:3]...)
	for range 3 {
		e.sync()
	}
	want := []string{trs[0].hash, trs[1].hash, trs[2].hash}
	if !slices.Equal(e.client.exported, want) {
		t.Fatalf("exports: %v, want %v", e.client.exported, want)
	}
	if e.record(waiting).Metadata != store.MetaNone {
		t.Fatal("a torrent without metadata is not exported")
	}
	e.cfg.ExportsPerRun = 0
	e.addTorrent("Four", plugin.SeedActive, map[string]string{"Four/x.mkv": "x"})
	e.sync()
	if len(e.client.exported) != 3 {
		t.Fatalf("no exports allowed: %v", e.client.exported)
	}
}

func TestExportOutcomes(t *testing.T) {
	e := newEnv(t)
	unsupported := e.addTorrent("Old", plugin.SeedActive, map[string]string{"Old/a.mkv": "aa"})
	e.client.exportErr[unsupported.hash] = fmt.Errorf("export: %w", plugin.ErrUnsupported)
	large := e.addTorrent("Large", plugin.SeedActive, map[string]string{"Large/a.mkv": "aa"})
	e.client.exports[large.hash] = make([]byte, maxMetadata+1)
	edge := e.addTorrent("Edge", plugin.SeedActive, map[string]string{"Edge/a.mkv": "aa"})
	e.client.exports[edge.hash] = append(metainfo(edge.files), make([]byte, 0)...)
	pending := e.addTorrent("Pending", plugin.SeedActive, map[string]string{"Pending/a.mkv": "aa"})
	e.client.exports[pending.hash] = nil
	broken := e.addTorrent("Broken", plugin.SeedActive, map[string]string{"Broken/a.mkv": "aa"})
	e.client.exports[broken.hash] = []byte("not a torrent")
	failing := e.addTorrent("Failing", plugin.SeedActive, map[string]string{"Failing/a.mkv": "aa"})
	e.client.exportErr[failing.hash] = errBoom
	e.sync()

	if r := e.record(unsupported); r.Metadata != store.MetaUnsupported || len(r.Files) != 1 || r.Files[0].Path != "Old/a.mkv" {
		t.Fatalf("unsupported: %s %+v", r.Metadata, r.Files)
	}
	if r := e.record(large); r.Metadata != store.MetaTooLarge || len(r.Files) != 1 {
		t.Fatalf("too large: %s %+v", r.Metadata, r.Files)
	}
	if r := e.record(edge); r.Metadata != store.MetaStored {
		t.Fatalf("a normal export: %s", r.Metadata)
	}
	for _, tr := range []torrent{pending, broken, failing} {
		if r := e.record(tr); r.Metadata != store.MetaNone || len(r.Files) != 0 {
			t.Fatalf("%s stays without metadata: %s %+v", tr.name, r.Metadata, r.Files)
		}
	}
	if !strings.Contains(e.logs.String(), "read an exported torrent") || !strings.Contains(e.logs.String(), "export a torrent") {
		t.Fatalf("failures are logged: %s", e.logs.String())
	}
}

func TestMetadataAtTheSizeCapIsKept(t *testing.T) {
	e := newEnv(t)
	tr := e.addTorrent("Cap", plugin.SeedActive, map[string]string{"Cap/a.mkv": "aa"})
	padded := padTo(metainfo(tr.files), maxMetadata)
	e.client.exports[tr.hash] = padded
	e.sync()
	if r := e.record(tr); len(padded) != maxMetadata || r.Metadata != store.MetaStored {
		t.Fatalf("%d bytes: %s", len(padded), r.Metadata)
	}
}

// padTo pads a .torrent to n bytes with a comment.
func padTo(b []byte, n int) []byte {
	for nx := n - len(b); nx > 0; nx-- {
		out := fmt.Sprintf("d7:comment%d:%s%s", nx, strings.Repeat("x", nx), b[1:])
		if len(out) == n {
			return []byte(out)
		}
	}
	return nil
}

func TestTorrentsTheClientStopsListingGoAfterTheGrace(t *testing.T) {
	e := newEnv(t)
	tr := e.addTorrent("Gone", plugin.SeedStopped, map[string]string{"Gone/a.mkv": "aa"})
	e.sync()
	e.client.snaps = nil
	e.now = e.now.Add(e.svc.d.MissingGrace - time.Second)
	e.sync()
	if !e.record(tr).InClient {
		t.Fatal("within the grace the torrent is still in its client")
	}
	e.now = e.now.Add(2 * time.Second)
	e.sync()
	if r := e.record(tr); r.InClient || r.Magnet == "" {
		t.Fatalf("after the grace: %+v", r)
	}
}

func TestAnUnreachableClientWritesNothing(t *testing.T) {
	e := newEnv(t)
	tr := e.addTorrent("Later", plugin.SeedActive, map[string]string{"Later/a.mkv": "aa"})
	e.client.listErr = errBoom
	e.sync()
	if recs, _ := e.st.Torrents().ByHash(e.ctx, tr.hash); len(recs) != 0 {
		t.Fatalf("records: %+v", recs)
	}
	if v := e.svc.Lifecycle(e.ctx, "qb"); v.LastError != "boom" || v.Backfilled || !v.Supported {
		t.Fatalf("health: %+v", v)
	}
	e.client.listErr = nil
	e.sync()
	if v := e.svc.Lifecycle(e.ctx, "qb"); v.LastError != "" || !v.Backfilled || !e.record(tr).InClient {
		t.Fatalf("the next sync catches up: %+v", v)
	}
}

func TestManyTorrentsTakeOneListCall(t *testing.T) {
	e := newEnv(t)
	e.cfg.ExportsPerRun = 0
	for i := range 700 {
		h := hashOf(fmt.Sprintf("t%03d", i))
		e.client.snaps = append(e.client.snaps, plugin.Snapshot{DownloadID: h, Name: h, SavePath: e.save,
			Magnet: "magnet:?xt=urn:btih:" + h})
	}
	e.sync()
	recs, _ := e.st.Torrents().ByClient(e.ctx, "qb")
	if e.client.lists != 1 || len(recs) != 700 {
		t.Fatalf("lists %d, records %d", e.client.lists, len(recs))
	}
}

func TestARemovedDownloadIsRecordedOnItsTorrent(t *testing.T) {
	e := newEnv(t)
	tr := e.addTorrent("Mine", plugin.SeedActive, map[string]string{"Mine/a.mkv": "aa"})
	d := e.download(tr, domain.StateDownloading, domain.KindMovie)
	e.sync()
	ev := domain.Event{Type: domain.EvDownloadRemoved, Actor: "user", OccurredAt: t0.Add(time.Hour),
		Data: domain.DownloadEventData{DownloadID: d.ID, Reason: "removed by user", Cause: "user", FilesRemoved: 2, FilesKept: 1}}
	e.svc.OnEvent(e.ctx, ev)
	rm := e.record(tr).Removal
	if rm == nil || rm.Cause != "user" || rm.By != "user" || rm.Reason != "removed by user" || rm.FilesRemoved != 2 ||
		rm.FilesKept != 1 || !rm.At.Equal(t0.Add(time.Hour)) {
		t.Fatalf("removal: %+v", rm)
	}
	if r := e.record(tr); !r.InClient || r.DownloadID != d.ID {
		t.Fatalf("the torrent may still be in its client, and stays lootarr's: %+v", r)
	}
	ev.Data = domain.DownloadEventData{DownloadID: d.ID, Reason: "again", Cause: "external"}
	e.svc.OnEvent(e.ctx, ev)
	if rm := e.record(tr).Removal; rm.Reason != "removed by user" {
		t.Fatalf("a recorded removal is kept: %+v", rm)
	}
	e.svc.OnEvent(e.ctx, domain.Event{Type: domain.EvDownloadRemoved, Data: "not download data"})
	e.svc.OnEvent(e.ctx, domain.Event{Type: domain.EvDownloadRemoved, Data: domain.DownloadEventData{DownloadID: 999}})
}

func TestARemovalWithoutATimeIsRecordedNow(t *testing.T) {
	e := newEnv(t)
	tr := e.addTorrent("Mine", plugin.SeedActive, map[string]string{"Mine/a.mkv": "aa"})
	d := e.download(tr, domain.StateDownloading, domain.KindMovie)
	e.sync()
	e.svc.OnEvent(e.ctx, domain.Event{Type: domain.EvDownloadRemoved, Actor: "automation",
		Data: domain.DownloadEventData{DownloadID: d.ID, Cause: "superseded"}})
	if rm := e.record(tr).Removal; rm == nil || !rm.At.Equal(t0) {
		t.Fatalf("removal: %+v", rm)
	}
}

func TestATorrentReAddedByHandIsNotLootarrsAgain(t *testing.T) {
	e := newEnv(t)
	tr := e.addTorrent("Back", plugin.SeedStopped, map[string]string{"Back/a.mkv": "aaaa"})
	d := e.download(tr, domain.StateImported, domain.KindMovie)
	e.cfg.Clients = map[domain.ObjectKey]config.ClientLifecycle{"qb": {AutoRemove: false}}
	e.sync()
	snaps := e.client.snaps
	e.client.snaps = nil
	d.State = domain.StateRemoved
	must(t, e.st.Queue().Save(e.ctx, d))
	e.svc.OnEvent(e.ctx, domain.Event{Type: domain.EvDownloadRemoved, Actor: "user", Data: domain.DownloadEventData{DownloadID: d.ID}})
	e.now = e.now.Add(time.Hour)
	e.sync()
	if r := e.record(tr); r.InClient || r.Removal == nil {
		t.Fatalf("after the removal: %+v", r)
	}

	e.client.snaps = snaps // added again by hand
	e.cfg.Clients = nil    // automatic removal on
	e.now = e.now.Add(time.Hour)
	e.sync()
	e.sync()
	r := e.record(tr)
	if r.DownloadID != 0 || r.Removal != nil || !r.InClient {
		t.Fatalf("re-added by hand: %+v", r)
	}
	if len(e.client.removed) != 0 {
		t.Fatalf("the sync never removes it: %v", e.client.removed)
	}
}

func TestATorrentBackInItsClientStaysLootarrsWhileADownloadIsLive(t *testing.T) {
	e := newEnv(t)
	tr := e.addTorrent("Blip", plugin.SeedActive, map[string]string{"Blip/a.mkv": "aaaa"})
	d := e.download(tr, domain.StateDownloading, domain.KindMovie)
	e.sync()
	snaps := e.client.snaps
	e.client.snaps = nil
	e.now = e.now.Add(time.Hour)
	e.sync() // the client lost it for a while
	e.client.snaps = snaps
	e.now = e.now.Add(time.Hour)
	e.sync()
	if r := e.record(tr); r.DownloadID != d.ID || !r.InClient {
		t.Fatalf("back with a live download: %+v", r)
	}
}

func TestATorrentLootarrGrabsLaterIsLinked(t *testing.T) {
	e := newEnv(t)
	tr := e.addTorrent("Later", plugin.SeedActive, map[string]string{"Later/a.mkv": "aaaa"})
	e.sync()
	e.now = e.now.Add(time.Hour)
	d := e.download(tr, domain.StateDownloading, domain.KindMovie)
	e.sync()
	if r := e.record(tr); r.DownloadID != d.ID {
		t.Fatalf("linked: %+v", r)
	}
}

func TestABackfilledTorrentOfARemovedDownloadIsLinked(t *testing.T) {
	e := newEnv(t)
	e.cfg.Clients = map[domain.ObjectKey]config.ClientLifecycle{"qb": {AutoRemove: false}}
	tr := e.addTorrent("Left", plugin.SeedStopped, map[string]string{"Left/a.mkv": "aaaa"})
	d := e.download(tr, domain.StateRemoved, domain.KindMovie)
	e.sync()
	if r := e.record(tr); r.DownloadID != d.ID {
		t.Fatalf("a leftover lootarr removed is still lootarr's: %+v", r)
	}
}

func TestAPrivateTorrentFileIsSealedEvenWhenTheClientSaysPublic(t *testing.T) {
	e := newEnv(t)
	tr := e.movie("P", plugin.SeedActive)
	b := e.client.exports[tr.hash]
	e.client.exports[tr.hash] = append(b[:len(b)-2:len(b)-2], "7:privatei1eee"...)
	e.sync()
	var sealed bool
	must(t, e.st.R().QueryRowContext(e.ctx, "SELECT sealed FROM torrent_metadata WHERE torrent_id = ?", e.record(tr).ID).Scan(&sealed))
	if !sealed {
		t.Fatal("the private flag of the .torrent file seals it")
	}
}

func TestAClientWithoutAFileListKeepsTheStoredFiles(t *testing.T) {
	e := newEnv(t)
	tr := e.addTorrent("Known", plugin.SeedActive, map[string]string{"Known/a.mkv": "aa"})
	e.client.exports[tr.hash] = nil // not ready yet: stays without metadata
	e.sync()
	must(t, e.st.Torrents().SetFiles(e.ctx, e.record(tr).ID, tr.files))

	e.client.exportErr[tr.hash] = fmt.Errorf("export: %w", plugin.ErrUnsupported)
	delete(e.client.files, tr.hash)
	e.sync()

	if r := e.record(tr); r.Metadata != store.MetaUnsupported || len(r.Files) != 1 {
		t.Fatalf("the stored files stay when the client lists none: %s %+v", r.Metadata, r.Files)
	}
}

func TestARunReadsOnlyAsManyRecordsAsItMayExport(t *testing.T) {
	e := newEnv(t)
	e.cfg.ExportsPerRun = 1
	gone := e.addTorrent("Gone", plugin.SeedActive, map[string]string{"Gone/x.mkv": "x"})
	e.client.exports[gone.hash] = nil // not ready: stays without metadata
	e.sync()
	e.client.snaps = nil // within the grace its record is still in the client
	next := e.addTorrent("Next", plugin.SeedActive, map[string]string{"Next/x.mkv": "x"})
	e.now = e.now.Add(time.Second)
	e.client.exported = nil
	e.sync()
	// the run reads one record (the oldest, no longer listed) and skips it;
	// the next one waits for a later run
	if len(e.client.exported) != 0 || e.record(next).Metadata != store.MetaNone {
		t.Fatalf("exports: %v, next: %s", e.client.exported, e.record(next).Metadata)
	}
}
