// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/lifecycle"
)

// archiveDatabase is a database at the schema before the torrent archive,
// with one library file, then migrated to the newest schema.
func archiveDatabase(t *testing.T) *sql.DB {
	t.Helper()
	dir := t.TempDir()
	db, err := openDB(filepath.Join(dir, DBFile), false, 1)
	must(t, err)
	t.Cleanup(func() { _ = db.Close() })
	all, err := loadMigrations(migrationFS)
	must(t, err)
	var before []migration
	for _, m := range all {
		if m.version < 440 {
			before = append(before, m)
		}
	}
	must(t, applyMigrations(ctx, db, before, "", filepath.Join(dir, "b"), Progress{}))
	_, err = db.Exec(`INSERT INTO library_files (item_kind, item_id, path, size, added_at) VALUES ('movie', 1, '/m/a.mkv', 7, 1)`)
	must(t, err)
	must(t, applyMigrations(ctx, db, all, "", filepath.Join(dir, "b"), Progress{}))
	return db
}

func schemaObject(t *testing.T, db *sql.DB, typ, name string) string {
	t.Helper()
	var q string
	if _, err := found(db.QueryRow("SELECT sql FROM sqlite_master WHERE type = ? AND name = ?", typ, name).Scan(&q)); err != nil {
		t.Fatal(err)
	}
	return q
}

func TestTheArchiveMigrationAppliesOnTheSchemaBefore(t *testing.T) {
	db := archiveDatabase(t)
	for _, tbl := range []string{"torrents", "torrent_metadata", "torrent_offers"} {
		if schemaObject(t, db, "table", tbl) == "" {
			t.Fatal("missing table", tbl)
		}
	}
	for _, idx := range []string{"library_files_size", "torrent_offers_open", "torrents_download", "torrents_in_client"} {
		if schemaObject(t, db, "index", idx) == "" {
			t.Fatal("missing index", idx)
		}
	}
	exec := func(q string, args ...any) error { _, err := db.Exec(q, args...); return err }
	must(t, exec(`INSERT INTO torrents (id, client, info_hash, first_seen, last_seen) VALUES (1, 'qb', 'aa', 1, 1)`))
	if exec(`INSERT INTO torrents (client, info_hash, first_seen, last_seen) VALUES ('qb', 'aa', 1, 1)`) == nil {
		t.Fatal("one row per client and hash")
	}
	must(t, exec(`INSERT INTO torrents (client, info_hash, first_seen, last_seen) VALUES ('other', 'aa', 1, 1)`))
	must(t, exec(`INSERT INTO torrent_metadata (torrent_id, bytes, stored_at) VALUES (1, x'01', 1)`))
	offer := `INSERT INTO torrent_offers (torrent_id, item_kind, item_id, file_path, state, offered_at) VALUES (1, 'movie', 1, '/m/a.mkv', ?, 1)`
	must(t, exec(offer, "open"))
	if exec(offer, "open") == nil {
		t.Fatal("one open offer per torrent and item")
	}
	must(t, exec(offer, "dismissed"))
	must(t, exec(offer, "dismissed"))
	must(t, exec(`DELETE FROM torrents WHERE id = 1`))
	var n int
	must(t, db.QueryRow(`SELECT (SELECT count(*) FROM torrent_metadata) + (SELECT count(*) FROM torrent_offers)`).Scan(&n))
	if n != 0 {
		t.Fatalf("metadata and offers go with their torrent: %d left", n)
	}
}

var tt0 = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

func seenOf(hash string) TorrentSeen {
	return TorrentSeen{InfoHash: hash, Name: "Name " + hash, Category: "movies", Magnet: "magnet:?xt=urn:btih:" + hash,
		SavePath: "/dl", Size: 100, Trackers: []string{"udp://t.example:80"}, Phase: lifecycle.PhaseDownloading}
}

func upsert(t *testing.T, r Torrents, client string, at time.Time, seen ...TorrentSeen) map[string]int64 {
	t.Helper()
	ids, err := r.Upsert(ctx, client, seen, at)
	must(t, err)
	return ids
}

func get(t *testing.T, r Torrents, id int64) TorrentRecord {
	t.Helper()
	x, ok, err := r.Get(ctx, id)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	return x
}

func idsOf(xs []TorrentRecord) []int64 {
	out := []int64{}
	for _, x := range xs {
		out = append(out, x.ID)
	}
	return out
}

func TestUpsertInsertsThenUpdatesAndKeepsTheFirstSighting(t *testing.T) {
	r := open(t, t.TempDir()).Torrents()
	done := tt0.Add(-time.Hour)
	first := seenOf("AAA")
	ids := upsert(t, r, "qb", tt0, first)
	id := ids["aaa"]
	x := get(t, r, id)
	want := TorrentRecord{ID: id, Client: "qb", InfoHash: "aaa", Name: "Name AAA", Size: 100, Category: "movies",
		Magnet: "magnet:?xt=urn:btih:AAA", Trackers: []string{"udp://t.example:80"}, Files: []lifecycle.File{}, SavePath: "/dl",
		Phase: lifecycle.PhaseDownloading, FirstSeen: tt0, LastSeen: tt0, InClient: true, Metadata: MetaNone,
		VerdictFiles: []lifecycle.FileVerdict{}}
	if len(ids) != 1 || !reflect.DeepEqual(x, want) {
		t.Fatalf("%v\n%+v\n%+v", ids, x, want)
	}
	later := TorrentSeen{InfoHash: "aaa", Name: "Renamed", Category: "tv", Magnet: "magnet:?xt=urn:btih:aaa&dn=x",
		SavePath: "/done", Size: 200, Trackers: []string{"https://u.example"}, Phase: lifecycle.PhaseSeeding, CompletedOn: &done,
		Ratio: 1.25, SeedingTime: 90 * time.Minute}
	again := upsert(t, r, "qb", tt0.Add(time.Minute), later, seenOf("bbb"))
	x = get(t, r, id)
	want.Name, want.Category, want.Magnet, want.SavePath, want.Size = "Renamed", "tv", later.Magnet, "/done", 200
	want.Ratio, want.SeedingTime = 1.25, 90*time.Minute
	want.Trackers, want.Phase, want.CompletedOn, want.LastSeen = later.Trackers, lifecycle.PhaseSeeding, &done, tt0.Add(time.Minute)
	if again["aaa"] != id || again["bbb"] == id || again["bbb"] == 0 || !reflect.DeepEqual(x, want) {
		t.Fatalf("%v\n%+v\n%+v", again, x, want)
	}
	if other := upsert(t, r, "other", tt0, seenOf("aaa")); other["aaa"] == id {
		t.Fatal("each client has its own record of a hash")
	}
	bare := TorrentSeen{InfoHash: "ccc"}
	cid := upsert(t, r, "qb", tt0, bare)["ccc"]
	must(t, r.SetFiles(ctx, cid, nil))
	must(t, r.SetVerdict(ctx, cid, lifecycle.VerdictInLibrary, nil, tt0))
	var lists string
	must(t, r.s.R().QueryRow("SELECT trackers || files || verdict_files FROM torrents WHERE id = ?", cid).Scan(&lists))
	if lists != "[][][]" {
		t.Fatalf("absent lists are stored as empty JSON arrays: %s", lists)
	}
}

// liveDownload stores a download of the client and hash in state.
func liveDownload(t *testing.T, s *Store, client, hash, state string) int64 {
	t.Helper()
	g, d := newGrab(1, hash)
	g.Downloader, d.Downloader = domain.ObjectKey(client), domain.ObjectKey(client)
	_, sd, err := s.Queue().CreateGrab(ctx, g, d)
	must(t, err)
	must(t, s.exec(ctx, "UPDATE downloads SET state = ? WHERE id = ?", state, sd.ID))
	return sd.ID
}

func TestAReappearedTorrentLosesItsLinkUnlessADownloadIsLive(t *testing.T) {
	cases := []struct {
		name       string
		gone       bool // left the client without a recorded removal
		removed    bool // lootarr removed it: out of the client
		recorded   bool // a removal recorded while the client still lists it
		download   func(t *testing.T, s *Store)
		keepsLinks bool
	}{
		{name: "still in the client", keepsLinks: true},
		{name: "recorded, still listed, no download", recorded: true, keepsLinks: true},
		{name: "recorded, still listed, removed download", recorded: true, keepsLinks: true,
			download: func(t *testing.T, s *Store) { liveDownload(t, s, "qb", "abc", "removed") }},
		{name: "removed, no download", removed: true},
		{name: "gone, no download", gone: true},
		{name: "removed, live download", removed: true, keepsLinks: true,
			download: func(t *testing.T, s *Store) { liveDownload(t, s, "qb", "ABC", "imported") }},
		{name: "gone, live download", gone: true, keepsLinks: true,
			download: func(t *testing.T, s *Store) { liveDownload(t, s, "qb", "abc", "downloading") }},
		{name: "removed download", removed: true,
			download: func(t *testing.T, s *Store) { liveDownload(t, s, "qb", "abc", "removed") }},
		{name: "live on another client", removed: true,
			download: func(t *testing.T, s *Store) { liveDownload(t, s, "other", "abc", "downloading") }},
		{name: "another hash live", gone: true,
			download: func(t *testing.T, s *Store) { liveDownload(t, s, "qb", "abd", "downloading") }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := open(t, t.TempDir())
			r := s.Torrents()
			id := upsert(t, r, "qb", tt0, seenOf("abc"))["abc"]
			must(t, r.Link(ctx, id, 42))
			rm := TorrentRemoval{At: tt0, Reason: "done", Cause: "imported_stopped", By: "automation", FilesRemoved: 2, FilesKept: 1}
			if c.removed {
				must(t, r.MarkRemoved(ctx, id, rm))
			}
			if c.recorded {
				must(t, r.RecordRemoval(ctx, id, rm))
			}
			if c.gone {
				_, err := r.MarkGone(ctx, "qb", nil, tt0.Add(time.Second))
				must(t, err)
			}
			if c.download != nil {
				c.download(t, s)
			}
			upsert(t, r, "qb", tt0.Add(time.Hour), seenOf("abc"))
			x := get(t, r, id)
			if !x.InClient {
				t.Fatal("a listed torrent is in its client")
			}
			if c.keepsLinks != (x.DownloadID == 42) {
				t.Fatalf("download link %d", x.DownloadID)
			}
			hadRemoval := c.removed || c.recorded
			if hadRemoval && c.keepsLinks != reflect.DeepEqual(x.Removal, &rm) || !hadRemoval && x.Removal != nil {
				t.Fatalf("removal %+v", x.Removal)
			}
			var counts int
			must(t, s.R().QueryRow(`SELECT files_removed + files_kept + length(removed_reason) + length(removed_cause)
				+ length(removed_by) FROM torrents WHERE id = ?`, id).Scan(&counts))
			if !c.keepsLinks && counts != 0 {
				t.Fatalf("removal fields left: %d", counts)
			}
		})
	}
}

func TestARemovalStaysWhileTheClientKeepsListingTheTorrent(t *testing.T) {
	s := open(t, t.TempDir())
	r := s.Torrents()
	id := upsert(t, r, "qb", tt0, seenOf("abc"))["abc"]
	must(t, r.Link(ctx, id, 42))
	must(t, r.MarkRemoved(ctx, id, TorrentRemoval{At: tt0, Reason: "done"}))
	dl := liveDownload(t, s, "qb", "abc", "imported")
	upsert(t, r, "qb", tt0.Add(time.Hour), seenOf("abc"))
	if x := get(t, r, id); x.DownloadID != 42 || x.Removal == nil || !x.InClient {
		t.Fatalf("a live download keeps both: %+v", x)
	}
	must(t, s.exec(ctx, "UPDATE downloads SET state = 'removed' WHERE id = ?", dl))
	upsert(t, r, "qb", tt0.Add(2*time.Hour), seenOf("abc"))
	if x := get(t, r, id); x.DownloadID != 42 || x.Removal == nil || !x.InClient {
		t.Fatalf("a torrent that never left its client stays lootarr's: %+v", x)
	}
	_, err := r.MarkGone(ctx, "qb", nil, tt0.Add(3*time.Hour))
	must(t, err)
	upsert(t, r, "qb", tt0.Add(4*time.Hour), seenOf("abc"))
	if x := get(t, r, id); x.DownloadID != 0 || x.Removal != nil || !x.InClient {
		t.Fatalf("back after it left: %+v", x)
	}
}

func TestRecordRemovalKeepsTheTorrentInItsClientAndItsPlan(t *testing.T) {
	r := open(t, t.TempDir()).Torrents()
	id := upsert(t, r, "qb", tt0, seenOf("abc"))["abc"]
	must(t, r.Link(ctx, id, 42))
	must(t, r.SetPlan(ctx, id, []byte(`{"step":"planned"}`)))
	rm := TorrentRemoval{At: tt0.Add(time.Hour), Reason: "removed by user", Cause: "user", By: "user", FilesRemoved: 2, FilesKept: 1}
	must(t, r.RecordRemoval(ctx, id, rm))
	x := get(t, r, id)
	if !x.InClient || x.DownloadID != 42 || string(x.Plan) != `{"step":"planned"}` || !reflect.DeepEqual(x.Removal, &rm) {
		t.Fatalf("%+v %+v", x, x.Removal)
	}
}

func TestATorrentRemovalSerialisesInCamelCase(t *testing.T) {
	b, err := json.Marshal(TorrentRemoval{At: tt0, Reason: "r", Cause: "c", By: "user", FilesRemoved: 2, FilesKept: 1})
	must(t, err)
	want := `{"at":"2026-12-01T10:00:00Z","reason":"r","cause":"c","by":"user","filesRemoved":2,"filesKept":1}`
	if string(b) != want {
		t.Fatalf("got %s\nwant %s", b, want)
	}
}

func TestMarkGoneTakesOnlyUnlistedRecordsOfThatClientSeenBeforeTheCutoff(t *testing.T) {
	r := open(t, t.TempDir()).Torrents()
	old := upsert(t, r, "qb", tt0, seenOf("aaa"), seenOf("bbb"), seenOf("ccc"))
	fresh := upsert(t, r, "qb", tt0.Add(time.Minute), seenOf("ddd"))
	other := upsert(t, r, "other", tt0, seenOf("eee"))
	n, err := r.MarkGone(ctx, "qb", []string{"BBB", "zzz"}, tt0.Add(time.Minute))
	if err != nil || n != 2 {
		t.Fatal(n, err)
	}
	inClient := map[int64]bool{}
	for _, id := range []int64{old["aaa"], old["bbb"], old["ccc"], fresh["ddd"], other["eee"]} {
		inClient[id] = get(t, r, id).InClient
	}
	want := map[int64]bool{old["aaa"]: false, old["bbb"]: true, old["ccc"]: false, fresh["ddd"]: true, other["eee"]: true}
	if !reflect.DeepEqual(inClient, want) {
		t.Fatalf("%v", inClient)
	}
	if n, err := r.MarkGone(ctx, "qb", []string{"bbb"}, tt0.Add(time.Minute)); err != nil || n != 0 {
		t.Fatalf("records already out of the client are not counted again: %d %v", n, err)
	}
	listed, err := r.ByClient(ctx, "qb")
	if err != nil || !reflect.DeepEqual(idsOf(listed), []int64{old["bbb"], fresh["ddd"]}) {
		t.Fatalf("%v %v", err, idsOf(listed))
	}
}

func TestLinkAndTheLookupsByDownloadAndHash(t *testing.T) {
	r := open(t, t.TempDir()).Torrents()
	a := upsert(t, r, "qb", tt0, seenOf("aaa"))["aaa"]
	b := upsert(t, r, "other", tt0, seenOf("aaa"))["aaa"]
	upsert(t, r, "qb", tt0, seenOf("bbb"))
	must(t, r.Link(ctx, a, 7))
	must(t, r.Link(ctx, b, 7))
	if x, ok, err := r.ByDownload(ctx, 7); err != nil || !ok || x.ID != b || x.DownloadID != 7 {
		t.Fatalf("the latest record of the download: %+v %v %v", x, ok, err)
	}
	if _, ok, err := r.ByDownload(ctx, 8); err != nil || ok {
		t.Fatal(ok, err)
	}
	if _, ok, err := r.Get(ctx, 999); err != nil || ok {
		t.Fatal(ok, err)
	}
	got, err := r.ByHash(ctx, "AAA")
	if err != nil || !reflect.DeepEqual(idsOf(got), []int64{a, b}) {
		t.Fatalf("%v %v", err, idsOf(got))
	}
}

func rawColumn[T any](t *testing.T, s *Store, q string, id int64) T {
	t.Helper()
	var v T
	must(t, s.R().QueryRow(q, id).Scan(&v))
	return v
}

func TestAPrivateTorrentsMagnetAndMetadataAreSealed(t *testing.T) {
	s := open(t, t.TempDir())
	r := s.Torrents()
	priv := seenOf("aaa")
	priv.Private, priv.Magnet = true, "magnet:?xt=urn:btih:aaa&tr=https://t.example/passkey/announce"
	ids := upsert(t, r, "qb", tt0, priv, seenOf("bbb"))
	magnet := "SELECT magnet FROM torrents WHERE id = ?"
	if raw := rawColumn[string](t, s, magnet, ids["aaa"]); !strings.HasPrefix(raw, sealPrefix) || strings.Contains(raw, "passkey") {
		t.Fatalf("stored %q", raw)
	}
	if raw := rawColumn[string](t, s, magnet, ids["bbb"]); raw != seenOf("bbb").Magnet {
		t.Fatalf("a public magnet is stored as is: %q", raw)
	}
	if x := get(t, r, ids["aaa"]); x.Magnet != priv.Magnet || !x.Private {
		t.Fatalf("%+v", x)
	}
	body := []byte("d8:announce30:https://t.example/passkey/annee")
	must(t, r.PutMetadata(ctx, ids["aaa"], body, true, tt0))
	must(t, r.PutMetadata(ctx, ids["bbb"], body, false, tt0))
	bytesOf := "SELECT bytes FROM torrent_metadata WHERE torrent_id = ?"
	if raw := rawColumn[[]byte](t, s, bytesOf, ids["aaa"]); !strings.HasPrefix(string(raw), sealPrefix) {
		t.Fatalf("stored %q", raw)
	}
	if raw := rawColumn[[]byte](t, s, bytesOf, ids["bbb"]); string(raw) != string(body) {
		t.Fatalf("public bytes are stored as is: %q", raw)
	}
	for _, id := range []int64{ids["aaa"], ids["bbb"]} {
		if b, ok, err := r.Metadata(ctx, id); err != nil || !ok || string(b) != string(body) {
			t.Fatalf("%q %v %v", b, ok, err)
		}
		if x := get(t, r, id); x.Metadata != MetaStored {
			t.Fatal(x.Metadata)
		}
	}
	must(t, s.exec(ctx, "UPDATE torrents SET magnet = 'v1:broken' WHERE id = ?", ids["aaa"]))
	if _, _, err := r.Get(ctx, ids["aaa"]); !errors.Is(err, ErrBadCiphertext) {
		t.Fatal(err)
	}
	must(t, s.exec(ctx, "UPDATE torrent_metadata SET bytes = x'7631' WHERE torrent_id = ?", ids["aaa"]))
	if _, ok, err := r.Metadata(ctx, ids["aaa"]); ok || !errors.Is(err, ErrBadCiphertext) {
		t.Fatal(ok, err)
	}
}

func TestMetadataStatesAndMissingMetadataOldestFirst(t *testing.T) {
	r := open(t, t.TempDir()).Torrents()
	c := upsert(t, r, "qb", tt0.Add(2*time.Minute), seenOf("ccc"))["ccc"]
	a := upsert(t, r, "qb", tt0, seenOf("aaa"))["aaa"]
	b := upsert(t, r, "qb", tt0.Add(time.Minute), seenOf("bbb"))["bbb"]
	stored := upsert(t, r, "qb", tt0, seenOf("sss"))["sss"]
	large := upsert(t, r, "qb", tt0, seenOf("lll"))["lll"]
	gone := upsert(t, r, "qb", tt0, seenOf("ggg"))["ggg"]
	upsert(t, r, "other", tt0, seenOf("ooo"))
	must(t, r.PutMetadata(ctx, stored, []byte("x"), false, tt0))
	must(t, r.SetMetadataState(ctx, large, MetaTooLarge))
	must(t, r.MarkRemoved(ctx, gone, TorrentRemoval{At: tt0}))
	if x := get(t, r, large); x.Metadata != MetaTooLarge {
		t.Fatal(x.Metadata)
	}
	if _, ok, err := r.Metadata(ctx, a); ok || err != nil {
		t.Fatal(ok, err)
	}
	got, err := r.MissingMetadata(ctx, "qb", 2)
	if err != nil || !reflect.DeepEqual(idsOf(got), []int64{a, b}) {
		t.Fatalf("%v %v", err, idsOf(got))
	}
	if got, _ := r.MissingMetadata(ctx, "qb", 10); !reflect.DeepEqual(idsOf(got), []int64{a, b, c}) {
		t.Fatal(idsOf(got))
	}
}

func TestFilesVerdictPlanAndRemoval(t *testing.T) {
	r := open(t, t.TempDir()).Torrents()
	id := upsert(t, r, "qb", tt0, seenOf("aaa"))["aaa"]
	files := []lifecycle.File{{Path: "A/a.mkv", Size: 90}, {Path: "A/a.nfo", Size: 1}}
	must(t, r.SetFiles(ctx, id, files))
	vf := []lifecycle.FileVerdict{{Path: "A/a.mkv", Class: lifecycle.ClassCopy, LibraryFile: 3, Size: 90, ModTime: tt0,
		LibModTime: tt0.Add(time.Hour), Importable: true}, {Path: "A/a.nfo", Class: lifecycle.ClassNone, Size: 1, ModTime: tt0}}
	must(t, r.SetVerdict(ctx, id, lifecycle.VerdictInLibrary, vf, tt0.Add(time.Minute)))
	x := get(t, r, id)
	if !reflect.DeepEqual(x.Files, files) || !reflect.DeepEqual(x.VerdictFiles, vf) || x.Verdict != lifecycle.VerdictInLibrary ||
		x.VerdictAt == nil || !x.VerdictAt.Equal(tt0.Add(time.Minute)) || x.Plan != nil {
		t.Fatalf("%+v", x)
	}
	if p, _ := r.Pending(ctx); len(p) != 0 {
		t.Fatal(idsOf(p))
	}
	other := upsert(t, r, "qb", tt0, seenOf("bbb"))["bbb"]
	must(t, r.SetPlan(ctx, id, []byte(`{"step":"planned"}`)))
	must(t, r.SetPlan(ctx, other, []byte(`{}`)))
	p, err := r.Pending(ctx)
	if err != nil || !reflect.DeepEqual(idsOf(p), []int64{id, other}) || string(p[0].Plan) != `{"step":"planned"}` {
		t.Fatalf("%v %v", err, idsOf(p))
	}
	must(t, r.SetPlan(ctx, other, nil))
	if p, _ := r.Pending(ctx); !reflect.DeepEqual(idsOf(p), []int64{id}) || get(t, r, other).Plan != nil {
		t.Fatal(idsOf(p))
	}
	rm := TorrentRemoval{At: tt0.Add(time.Hour), Reason: "imported and stopped", Cause: "imported_stopped", By: "automation",
		FilesRemoved: 1, FilesKept: 1}
	must(t, r.MarkRemoved(ctx, id, rm))
	x = get(t, r, id)
	if x.Plan != nil || x.InClient || !reflect.DeepEqual(x.Removal, &rm) {
		t.Fatalf("%+v %+v", x, x.Removal)
	}
	if p, _ := r.Pending(ctx); len(p) != 0 {
		t.Fatal(idsOf(p))
	}
}

func TestForgetDropsTheRecordWithItsMetadataAndOffers(t *testing.T) {
	r := open(t, t.TempDir()).Torrents()
	ids := upsert(t, r, "qb", tt0, seenOf("aaa"), seenOf("bbb"))
	for _, id := range []int64{ids["aaa"], ids["bbb"]} {
		must(t, r.PutMetadata(ctx, id, []byte("x"), false, tt0))
		_, _, err := r.PutOffer(ctx, TorrentOffer{TorrentID: id, Item: domain.ItemRef{Kind: domain.KindMovie, ID: 1}, Path: "/m/a.mkv", OfferedAt: tt0})
		must(t, err)
	}
	must(t, r.Forget(ctx, ids["aaa"]))
	if _, ok, err := r.Get(ctx, ids["aaa"]); ok || err != nil {
		t.Fatal(ok, err)
	}
	if _, ok, err := r.Metadata(ctx, ids["aaa"]); ok || err != nil {
		t.Fatal(ok, err)
	}
	offers, err := r.Offers(ctx, "")
	if err != nil || len(offers) != 1 || offers[0].TorrentID != ids["bbb"] {
		t.Fatalf("%v %+v", err, offers)
	}
	if _, ok, _ := r.Metadata(ctx, ids["bbb"]); !ok {
		t.Fatal("the other record keeps its metadata")
	}
}

func TestPageFiltersAndPagesLastSeenFirst(t *testing.T) {
	r := open(t, t.TempDir()).Torrents()
	named := func(hash, name string) TorrentSeen { x := seenOf(hash); x.Name = name; return x }
	a := upsert(t, r, "qb", tt0, named("aaa", "The.Movie.2020"))["aaa"]
	b := upsert(t, r, "qb", tt0.Add(time.Minute), named("bbb", "Other.Show"))["bbb"]
	c := upsert(t, r, "qb", tt0.Add(time.Minute), named("ccc", "another movie"))["ccc"]
	d := upsert(t, r, "other", tt0.Add(2*time.Minute), named("ddd", "MOVIE.Three"))["ddd"]
	must(t, r.Link(ctx, b, 5))
	must(t, r.Link(ctx, d, 6))
	must(t, r.MarkRemoved(ctx, c, TorrentRemoval{At: tt0}))
	yes, no := true, false
	cases := []struct {
		f    TorrentFilter
		want []int64
	}{
		{TorrentFilter{}, []int64{d, c, b, a}},
		{TorrentFilter{Client: "qb"}, []int64{c, b, a}},
		{TorrentFilter{Grabbed: &yes}, []int64{d, b}},
		{TorrentFilter{Grabbed: &no}, []int64{c, a}},
		{TorrentFilter{InClient: &yes}, []int64{d, b, a}},
		{TorrentFilter{InClient: &no}, []int64{c}},
		{TorrentFilter{Query: "movie"}, []int64{d, c, a}},
		{TorrentFilter{Client: "qb", Query: "MOVIE", InClient: &yes, Grabbed: &no}, []int64{a}},
	}
	for _, tc := range cases {
		got, next, err := r.Page(ctx, tc.f, "", 10)
		if err != nil || next != "" || !reflect.DeepEqual(idsOf(got), tc.want) {
			t.Errorf("%+v: %v %q %v", tc.f, err, next, idsOf(got))
		}
	}
	var all []int64
	cursor := ""
	for range 3 {
		got, next, err := r.Page(ctx, TorrentFilter{}, cursor, 3)
		must(t, err)
		all = append(all, idsOf(got)...)
		if cursor = next; cursor == "" {
			break
		}
	}
	if !reflect.DeepEqual(all, []int64{d, c, b, a}) {
		t.Fatalf("pages %v", all)
	}
	got, next, err := r.Page(ctx, TorrentFilter{}, "", 0)
	if err != nil || !reflect.DeepEqual(idsOf(got), []int64{d}) || next == "" {
		t.Fatalf("at least one per page: %v %v %q", err, idsOf(got), next)
	}
	got, next, err = r.Page(ctx, TorrentFilter{}, "", 4)
	if err != nil || len(got) != 4 || next != "" {
		t.Fatalf("an exactly full last page has no next: %v %d %q", err, len(got), next)
	}
	for _, bad := range []string{"x|1", "1|x", "1"} {
		if _, _, err := r.Page(ctx, TorrentFilter{}, bad, 3); !errors.Is(err, ErrBadCursor) {
			t.Fatalf("%q: %v", bad, err)
		}
	}
}

func TestOffersStayOneOpenPerTorrentAndItem(t *testing.T) {
	r := open(t, t.TempDir()).Torrents()
	ids := upsert(t, r, "qb", tt0, seenOf("aaa"), seenOf("bbb"))
	movie := domain.ItemRef{Kind: domain.KindMovie, ID: 1}
	o := TorrentOffer{TorrentID: ids["aaa"], Item: movie, Path: "/m/a.mkv", OfferedAt: tt0}
	first, created, err := r.PutOffer(ctx, o)
	if err != nil || !created || first == 0 {
		t.Fatal(first, created, err)
	}
	o.OfferedAt = tt0.Add(time.Minute)
	if again, created, err := r.PutOffer(ctx, o); err != nil || created || again != first {
		t.Fatal(again, created, err)
	}
	ep := domain.ItemRef{Kind: domain.KindTV, ID: 1}
	other, _, err := r.PutOffer(ctx, TorrentOffer{TorrentID: ids["bbb"], Item: ep, Path: "/tv/e.mkv", OfferedAt: tt0.Add(time.Hour)})
	must(t, err)
	got, ok, err := r.Offer(ctx, first)
	want := TorrentOffer{ID: first, TorrentID: ids["aaa"], Item: movie, Path: "/m/a.mkv", State: "open", OfferedAt: tt0}
	if err != nil || !ok || !reflect.DeepEqual(got, want) {
		t.Fatalf("%v %v %+v", err, ok, got)
	}
	if _, ok, err := r.Offer(ctx, 999); ok || err != nil {
		t.Fatal(ok, err)
	}
	must(t, r.CloseOffer(ctx, first, "dismissed", tt0.Add(2*time.Hour)))
	must(t, r.CloseOffer(ctx, first, "accepted", tt0.Add(3*time.Hour)))
	got, _, _ = r.Offer(ctx, first)
	if got.State != "dismissed" || got.ClosedAt == nil || !got.ClosedAt.Equal(tt0.Add(2*time.Hour)) {
		t.Fatalf("a closed offer stays as it closed: %+v", got)
	}
	reopened, created, err := r.PutOffer(ctx, o)
	if err != nil || !created || reopened == first {
		t.Fatal(reopened, created, err)
	}
	offerIDs := func(xs []TorrentOffer) []int64 {
		out := []int64{}
		for _, x := range xs {
			out = append(out, x.ID)
		}
		return out
	}
	all, err := r.Offers(ctx, "")
	if err != nil || !reflect.DeepEqual(offerIDs(all), []int64{other, reopened, first}) {
		t.Fatalf("newest first: %v %v", err, offerIDs(all))
	}
	if open, _ := r.Offers(ctx, "open"); !reflect.DeepEqual(offerIDs(open), []int64{other, reopened}) {
		t.Fatal(offerIDs(open))
	}
	if open, err := r.OpenOffersOf(ctx, movie); err != nil || !reflect.DeepEqual(offerIDs(open), []int64{reopened}) {
		t.Fatal(err, offerIDs(open))
	}
	if open, _ := r.OpenOffersOf(ctx, domain.ItemRef{Kind: domain.KindMovie, ID: 2}); len(open) != 0 {
		t.Fatal(offerIDs(open))
	}
}

func TestTorrentsReportAStoreError(t *testing.T) {
	s := open(t, t.TempDir())
	r := s.Torrents()
	ids := upsert(t, r, "qb", tt0, seenOf("aaa"))
	s.Close()
	id := ids["aaa"]
	errs := []error{}
	add := func(err error) { errs = append(errs, err) }
	_, err := r.Upsert(ctx, "qb", []TorrentSeen{seenOf("bbb")}, tt0)
	add(err)
	_, err = r.MarkGone(ctx, "qb", nil, tt0)
	add(err)
	add(r.Link(ctx, id, 1))
	add(r.RecordRemoval(ctx, id, TorrentRemoval{At: tt0}))
	_, err = r.ByClient(ctx, "qb")
	add(err)
	_, _, err = r.Page(ctx, TorrentFilter{}, "", 1)
	add(err)
	_, _, err = r.Get(ctx, id)
	add(err)
	add(r.PutMetadata(ctx, id, []byte("x"), false, tt0))
	_, _, err = r.Metadata(ctx, id)
	add(err)
	_, _, err = r.PutOffer(ctx, TorrentOffer{TorrentID: id})
	add(err)
	_, err = r.Offers(ctx, "")
	add(err)
	for i, err := range errs {
		if err == nil {
			t.Errorf("call %d on a closed store", i)
		}
	}
}

func TestStoreWritesFailInsideTheirTransaction(t *testing.T) {
	r := open(t, t.TempDir()).Torrents()
	if _, _, err := r.PutOffer(ctx, TorrentOffer{TorrentID: 999, Item: domain.ItemRef{Kind: domain.KindMovie, ID: 1}}); err == nil {
		t.Fatal("an offer needs its torrent")
	}
	if err := r.PutMetadata(ctx, 999, []byte("x"), false, tt0); err == nil {
		t.Fatal("metadata needs its torrent")
	}
}
