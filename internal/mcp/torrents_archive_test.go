// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package mcp

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/keeper"
	"github.com/jrand0m/lootarr/internal/lifecycle"
	"github.com/jrand0m/lootarr/internal/queue"
	"github.com/jrand0m/lootarr/internal/store"
)

// fakeTorrents is the keeper as the torrent tools see it: it records what
// it was asked and answers what the test set.
type fakeTorrents struct {
	recs    []store.TorrentRecord
	next    string
	filter  store.TorrentFilter
	cursor  string
	limit   int
	view    keeper.CleanupView
	result  keeper.CleanupResult
	readd   keeper.Readd
	offers  []keeper.OfferView
	asked   []string
	err     error
	only    []int64
	checked bool
}

func (f *fakeTorrents) Archive(_ context.Context, fl store.TorrentFilter, cursor string, limit int) ([]store.TorrentRecord, string, error) {
	f.filter, f.cursor, f.limit = fl, cursor, limit
	return f.recs, f.next, f.err
}

func (f *fakeTorrents) find(match func(store.TorrentRecord) bool) (store.TorrentRecord, error) {
	for _, r := range f.recs {
		if match(r) {
			return r, f.err
		}
	}
	return store.TorrentRecord{}, keeper.ErrNotFound
}

func (f *fakeTorrents) Torrent(_ context.Context, id int64) (store.TorrentRecord, error) {
	return f.find(func(r store.TorrentRecord) bool { return r.ID == id })
}

func (f *fakeTorrents) TorrentOfDownload(_ context.Context, downloadID int64) (store.TorrentRecord, error) {
	return f.find(func(r store.TorrentRecord) bool { return r.DownloadID == downloadID })
}

func (f *fakeTorrents) Cleanup(_ context.Context, client domain.ObjectKey, check bool) (keeper.CleanupView, error) {
	f.asked, f.checked = append(f.asked, "cleanup "+string(client)), check
	return f.view, f.err
}

func (f *fakeTorrents) ConfirmCleanup(_ context.Context, client domain.ObjectKey, group lifecycle.GroupKey, expect int, only []int64) (keeper.CleanupResult, error) {
	f.asked, f.only = append(f.asked, fmt.Sprintf("confirm %s %s %d", client, group, expect)), only
	return f.result, f.err
}

func (f *fakeTorrents) Redownload(_ context.Context, id int64) (keeper.Readd, error) {
	f.asked = append(f.asked, fmt.Sprintf("redownload %d", id))
	return f.readd, f.err
}

func (f *fakeTorrents) Offers(_ context.Context, state string) ([]keeper.OfferView, error) {
	f.asked = append(f.asked, "offers "+state)
	return f.offers, f.err
}

func (f *fakeTorrents) AnswerOffer(_ context.Context, id int64, accept bool) (keeper.OfferView, *keeper.Readd, error) {
	f.asked = append(f.asked, fmt.Sprintf("answer %d %v", id, accept))
	if f.err != nil {
		return keeper.OfferView{}, nil, f.err
	}
	if !accept {
		return keeper.OfferView{ID: id, State: keeper.OfferDismissed}, nil, nil
	}
	return keeper.OfferView{ID: id, State: keeper.OfferAccepted}, &f.readd, nil
}

var (
	seenFirst = time.Date(2026, 3, 1, 8, 0, 0, 0, time.UTC)
	seenLast  = time.Date(2026, 3, 9, 8, 0, 0, 0, time.UTC)
)

// archived are three records: a public grabbed one that was removed, a
// private one and one lootarr did not grab.
func archived() []store.TorrentRecord {
	return []store.TorrentRecord{
		{ID: 7, Client: "qbit", InfoHash: "abc", Name: "Show.S01", Size: 4 << 30, Category: "tv", Magnet: "magnet:?xt=urn:btih:abc",
			Trackers: []string{"udp://tracker.example:1337"}, Files: []lifecycle.File{{Path: "Show.S01/e1.mkv", Size: 4 << 30}},
			Phase: lifecycle.PhaseStopped, DownloadID: 1, FirstSeen: seenFirst, LastSeen: seenLast, Metadata: store.MetaStored,
			Verdict: lifecycle.VerdictInLibrary, Removal: &store.TorrentRemoval{At: seenLast, Reason: "imported and stopped",
				Cause: lifecycle.CauseImportedStopped, By: keeper.ByAutomation, FilesRemoved: 1, FilesKept: 2}},
		{ID: 8, Client: "qbit", InfoHash: "def", Name: "Private.Film", Private: true, Magnet: "magnet:?xt=urn:btih:def&tr=https://t.example/passkey",
			Phase: lifecycle.PhaseSeeding, DownloadID: 2, FirstSeen: seenFirst, LastSeen: seenLast, InClient: true, Metadata: store.MetaNone},
		{ID: 9, Client: "qbit", InfoHash: "ghi", Name: "Linux.iso", Phase: lifecycle.PhaseSeeding, FirstSeen: seenFirst, LastSeen: seenLast,
			InClient: true, Metadata: store.MetaTooLarge},
	}
}

func torrentHarness(t *testing.T) (*harness, *fakeTorrents) {
	t.Helper()
	h := newHarness(t)
	h.tor.recs = archived()
	return h, h.tor
}

func TestListTorrentArchive(t *testing.T) {
	h, f := torrentHarness(t)
	f.next = "c2"
	out := h.ok(t, "list_torrent_archive", map[string]any{"client": "qbit", "grabbed": false, "inClient": true, "query": "linux",
		"cursor": "c1"}, "3 torrents", `"c2"`)
	if f.filter.Client != "qbit" || f.filter.Query != "linux" || f.filter.Grabbed == nil || *f.filter.Grabbed ||
		f.filter.InClient == nil || !*f.filter.InClient || f.cursor != "c1" || f.limit != DefaultLimit {
		t.Fatalf("filter %+v cursor %q limit %d", f.filter, f.cursor, f.limit)
	}
	if out.Data["nextCursor"] != "c2" {
		t.Fatalf("next %v", out.Data)
	}
	items := out.Data["items"].([]any)
	first, private := items[0].(map[string]any), items[1].(map[string]any)
	for _, it := range items {
		if _, ok := it.(map[string]any)["magnet"]; ok {
			t.Fatalf("the archive list never carries a magnet: %v", it)
		}
	}
	if first["grabbed"] != true || first["downloadId"] != float64(1) || first["infoHash"] != "abc" || first["phase"] != "stopped" ||
		first["verdict"] != "in-library" || first["metadata"] != "stored" || first["inClient"] != false {
		t.Fatalf("first %v", first)
	}
	removal := first["removal"].(map[string]any)
	if removal["cause"] != "imported_stopped" || removal["filesRemoved"] != float64(1) || removal["filesKept"] != float64(2) {
		t.Fatalf("removal %v", removal)
	}
	if !reflect.DeepEqual(private["trackers"], []any{}) || private["private"] != true {
		t.Fatalf("no trackers lists none: %v", private)
	}
	if third := items[2].(map[string]any); third["grabbed"] != false || third["downloadId"] != nil {
		t.Fatalf("not grabbed %v", third)
	}
}

func TestListTorrentArchivePaging(t *testing.T) {
	h, f := torrentHarness(t)
	out := h.ok(t, "list_torrent_archive", map[string]any{"limit": 500})
	if f.limit != MaxLimit || f.filter.Grabbed != nil || f.filter.InClient != nil {
		t.Fatalf("limit %d filter %+v", f.limit, f.filter)
	}
	if _, ok := out.Data["nextCursor"]; ok {
		t.Fatalf("last page has no cursor: %v", out.Data)
	}
	h.ok(t, "list_torrent_archive", map[string]any{"limit": 3})
	if f.limit != 3 {
		t.Fatalf("limit %d", f.limit)
	}
	f.err = fmt.Errorf("page: %w", store.ErrBadCursor)
	h.fails(t, "list_torrent_archive", map[string]any{"cursor": "zz"}, "invalid_argument: ")
}

func TestGetTorrent(t *testing.T) {
	h, _ := torrentHarness(t)
	out := h.ok(t, "get_torrent", map[string]any{"id": 7}, "Show.S01")
	if out.Data["magnet"] != "magnet:?xt=urn:btih:abc" || out.Data["id"] != float64(7) || out.Data["note"] != nil {
		t.Fatalf("public %v", out.Data)
	}
	files := out.Data["files"].([]any)
	if len(files) != 1 || files[0].(map[string]any)["p"] != "Show.S01/e1.mkv" {
		t.Fatalf("files %v", files)
	}
	if dl := out.Data["download"].(map[string]any); dl["id"] != float64(1) || dl["state"] != "downloading" {
		t.Fatalf("download %v", dl)
	}
	priv := h.ok(t, "get_torrent", map[string]any{"downloadId": 2}, "Private.Film", "private torrent: copy its magnet in the web UI")
	if priv.Data["magnet"] != "" || priv.Data["note"] != "private torrent: copy its magnet in the web UI" || priv.Data["id"] != float64(8) {
		t.Fatalf("private %v", priv.Data)
	}
	if strings.Contains(priv.Text+fmt.Sprint(priv.Data), "passkey") {
		t.Fatalf("a private magnet leaked: %v", priv.Data)
	}
	if _, ok := priv.Data["download"]; ok {
		t.Fatalf("a download the queue does not know is left out: %v", priv.Data)
	}
	untracked := h.ok(t, "get_torrent", map[string]any{"id": 9})
	if _, ok := untracked.Data["download"]; ok || !reflect.DeepEqual(untracked.Data["files"], []any{}) {
		t.Fatalf("untracked %v", untracked.Data)
	}
}

func TestGetTorrentRefusals(t *testing.T) {
	h, _ := torrentHarness(t)
	h.fails(t, "get_torrent", map[string]any{}, "invalid_argument: ")
	h.fails(t, "get_torrent", map[string]any{"id": 7, "downloadId": 1}, "invalid_argument: ")
	h.fails(t, "get_torrent", map[string]any{"id": 99}, "not_found: ")
	h.fails(t, "get_torrent", map[string]any{"downloadId": 99}, "not_found: ")
}

func TestGetDownloadNamesItsTorrent(t *testing.T) {
	h, _ := torrentHarness(t)
	h.dl.torrent = &queue.TorrentRef{ID: 7, MagnetAvailable: true, Removal: &store.TorrentRemoval{Reason: "imported and stopped", FilesKept: 2}}
	out := h.ok(t, "get_download", map[string]any{"id": 1})
	tor := out.Data["torrent"].(map[string]any)
	if tor["id"] != float64(7) || tor["magnetAvailable"] != true || tor["private"] != false ||
		tor["removal"].(map[string]any)["filesKept"] != float64(2) {
		t.Fatalf("torrent %v", tor)
	}
}

// members are n cleanup members named m1…mn.
func members(n int) []lifecycle.Member {
	out := make([]lifecycle.Member, n)
	for i := range out {
		out[i] = lifecycle.Member{TorrentID: int64(i + 1), Name: fmt.Sprintf("m%d", i+1), Size: int64(100 - i),
			Phase: lifecycle.PhaseStopped, Verdict: lifecycle.VerdictInLibrary, Removable: true, Keep: 1}
	}
	return out
}

func cleanupView() keeper.CleanupView {
	return keeper.CleanupView{Client: "qbit", CheckedAt: seenLast, Checking: 2,
		Groups: []lifecycle.Group{
			{Key: lifecycle.GroupImportedStopped, Count: 12, Size: 1200, Removable: 11, RemovableSize: 1100, Kept: 1, Members: members(12)},
			{Key: lifecycle.GroupGivenUp, Count: 11, Members: members(11)},
			{Key: lifecycle.GroupStuckUntracked, Count: 10, Members: members(10)},
			{Key: lifecycle.GroupFinishedUntracked, Members: []lifecycle.Member{{TorrentID: 5, Name: "only copy",
				Phase: lifecycle.PhaseSeeding, Verdict: lifecycle.VerdictOnlyCopy, Why: "only copy: the library does not hold these files",
				Waiting: true}}},
		},
		Excluded: keeper.CleanupExcluded{KeepSeeding: 4, Held: 1}}
}

// shown is a group's member names and its more count.
func shown(g any) ([]string, any) {
	m := g.(map[string]any)
	var names []string
	for _, x := range m["members"].([]any) {
		names = append(names, x.(map[string]any)["name"].(string))
	}
	return names, m["more"]
}

func TestTorrentCleanupTrimsMembers(t *testing.T) {
	h, f := torrentHarness(t)
	f.view = cleanupView()
	out := h.ok(t, "torrent_cleanup", map[string]any{"client": "qbit"}, "qbit: 33 torrents", "11 can go", "2 checking")
	if f.asked[0] != "cleanup qbit" || f.checked {
		t.Fatalf("asked %v check %v", f.asked, f.checked)
	}
	groups := out.Data["groups"].([]any)
	wantMore := []float64{2, 1, 0, 0}
	wantShown := []int{10, 10, 10, 1}
	for i, g := range groups {
		names, more := shown(g)
		if len(names) != wantShown[i] || more != wantMore[i] {
			t.Errorf("group %d: %d shown, more %v", i, len(names), more)
		}
	}
	first := groups[0].(map[string]any)
	if first["key"] != "imported-stopped" || first["count"] != float64(12) || first["removable"] != float64(11) ||
		first["removableSize"] != float64(1100) || first["kept"] != float64(1) || first["size"] != float64(1200) {
		t.Fatalf("group %v", first)
	}
	m := first["members"].([]any)[0].(map[string]any)
	if m["torrentId"] != float64(1) || m["phase"] != "stopped" || m["verdict"] != "in-library" || m["removable"] != true ||
		m["keep"] != float64(1) || m["delete"] != float64(0) || m["why"] != "" || m["waiting"] != nil {
		t.Fatalf("member %v", m)
	}
	last := groups[3].(map[string]any)["members"].([]any)[0].(map[string]any)
	if last["waiting"] != true || last["why"] != "only copy: the library does not hold these files" {
		t.Fatalf("kept member %v", last)
	}
	ex := out.Data["excluded"].(map[string]any)
	if out.Data["client"] != "qbit" || out.Data["checking"] != float64(2) || ex["keepSeeding"] != float64(4) || ex["held"] != float64(1) {
		t.Fatalf("view %v", out.Data)
	}
}

func TestTorrentCleanupPagesOneGroup(t *testing.T) {
	h, f := torrentHarness(t)
	f.view = cleanupView()
	out := h.ok(t, "torrent_cleanup", map[string]any{"client": "qbit", "group": "imported-stopped", "page": 2})
	groups := out.Data["groups"].([]any)
	if len(groups) != 1 {
		t.Fatalf("one group: %v", groups)
	}
	if names, more := shown(groups[0]); !reflect.DeepEqual(names, []string{"m11", "m12"}) || more != float64(0) {
		t.Fatalf("page 2: %v more %v", names, more)
	}
	out = h.ok(t, "torrent_cleanup", map[string]any{"client": "qbit", "group": "given-up", "page": 3})
	if names, more := shown(out.Data["groups"].([]any)[0]); len(names) != 0 || more != float64(0) {
		t.Fatalf("past the end: %v more %v", names, more)
	}
	out = h.ok(t, "torrent_cleanup", map[string]any{"client": "qbit", "page": 1})
	if names, _ := shown(out.Data["groups"].([]any)[0]); names[0] != "m1" || len(out.Data["groups"].([]any)) != 4 {
		t.Fatalf("page 1: %v", names)
	}
	h.fails(t, "torrent_cleanup", map[string]any{"client": "qbit", "group": "nope"}, "invalid_argument: group")
}

func TestTorrentCleanupFindsTheTorrentClient(t *testing.T) {
	h, f := torrentHarness(t)
	f.view = cleanupView()
	h.dl.clients = []queue.ClientView{{Key: "sab", Protocols: []domain.Protocol{domain.ProtoUsenet}},
		{Key: "qbit", Protocols: []domain.Protocol{domain.ProtoTorrent}}}
	h.ok(t, "torrent_cleanup", nil, "qbit")
	if f.asked[0] != "cleanup qbit" {
		t.Fatalf("asked %v", f.asked)
	}
	h.dl.clients = append(h.dl.clients, queue.ClientView{Key: "deluge", Protocols: []domain.Protocol{domain.ProtoTorrent}})
	h.fails(t, "torrent_cleanup", map[string]any{}, "invalid_argument: client: name one of qbit, deluge")
	h.dl.clients = h.dl.clients[:1]
	h.fails(t, "torrent_cleanup", map[string]any{}, "unavailable: ")
	if len(f.asked) != 1 {
		t.Fatalf("nothing asked without a client: %v", f.asked)
	}
	f.err = fmt.Errorf("%w: connection refused", keeper.ErrUnavailable)
	h.fails(t, "torrent_cleanup", map[string]any{"client": "qbit"}, "unavailable: ")
}

func TestTorrentCleanupWithoutDownloadClients(t *testing.T) {
	h, _ := torrentHarness(t)
	s := New(Deps{Config: h.cfg.Load, Torrents: h.tor})
	if _, err := s.Invoke(context.Background(), "test", "torrent_cleanup", nil); err == nil ||
		!strings.Contains(err.Error(), "invalid_argument: client") {
		t.Fatalf("err %v", err)
	}
	res, err := s.Invoke(context.Background(), "test", "get_torrent", []byte(`{"id":7}`))
	if err != nil || res.Data.(TorrentDetailOut).Download != nil {
		t.Fatalf("without the queue no download is named: %+v %v", res, err)
	}
	if New(Deps{Config: h.cfg.Load}).byName["torrent_cleanup"] != nil {
		t.Fatal("the torrent tools need the keeper")
	}
}

func outcomes(n int) []keeper.CleanupOutcome {
	out := make([]keeper.CleanupOutcome, n)
	for i := range out {
		out[i] = keeper.CleanupOutcome{TorrentID: int64(i + 1), Name: fmt.Sprintf("t%d", i+1), Outcome: keeper.OutcomeRemoved, FilesKept: 1}
	}
	return out
}

func TestConfirmTorrentCleanup(t *testing.T) {
	h, f := torrentHarness(t)
	f.result = keeper.CleanupResult{Results: outcomes(12), Removed: 11, Kept: 1}
	out := h.ok(t, "confirm_torrent_cleanup", map[string]any{"client": "qbit", "group": "imported-stopped", "expect": 12},
		"removed 11", "kept 1", "failed 0")
	if f.asked[0] != "confirm qbit imported-stopped 12" || f.only != nil {
		t.Fatalf("asked %v only %v", f.asked, f.only)
	}
	res := out.Data["results"].([]any)
	if len(res) != 10 || out.Data["more"] != float64(2) || out.Data["removed"] != float64(11) || out.Data["kept"] != float64(1) ||
		out.Data["failed"] != float64(0) {
		t.Fatalf("result %v", out.Data)
	}
	if r := res[0].(map[string]any); r["torrentId"] != float64(1) || r["outcome"] != "removed" || r["filesKept"] != float64(1) {
		t.Fatalf("outcome %v", r)
	}
	f.result = keeper.CleanupResult{Results: outcomes(10), Removed: 10}
	if out := h.ok(t, "confirm_torrent_cleanup", map[string]any{"client": "qbit", "group": "given-up", "expect": 10}); out.Data["more"] != float64(0) ||
		len(out.Data["results"].([]any)) != 10 {
		t.Fatalf("ten %v", out.Data)
	}
	f.result = keeper.CleanupResult{}
	if out := h.ok(t, "confirm_torrent_cleanup", map[string]any{"client": "qbit", "group": "given-up", "expect": 0}); !reflect.DeepEqual(out.Data["results"], []any{}) {
		t.Fatalf("none %v", out.Data)
	}
	tool := h.s.byName["confirm_torrent_cleanup"]
	if !tool.Write || !tool.Destructive {
		t.Fatal("confirm_torrent_cleanup removes torrents")
	}
	if out := h.callOn(t, h.s.NewSession(KeyRead), "confirm_torrent_cleanup", map[string]any{"client": "qbit", "group": "given-up", "expect": 1}); !out.IsError {
		t.Fatal("the cleanup needs the write scope")
	}
}

func TestConfirmTorrentCleanupRefusals(t *testing.T) {
	h, f := torrentHarness(t)
	h.fails(t, "confirm_torrent_cleanup", map[string]any{"group": "given-up", "expect": 1}, "invalid_argument: client")
	if len(f.asked) != 0 {
		t.Fatalf("asked %v", f.asked)
	}
	f.err = keeper.CleanupChanged{Removable: 7}
	h.fails(t, "confirm_torrent_cleanup", map[string]any{"client": "qbit", "group": "given-up", "expect": 9},
		"conflict: cleanup_changed 7: ")
	f.err = keeper.ErrUnknownGroup
	h.fails(t, "confirm_torrent_cleanup", map[string]any{"client": "qbit", "group": "x", "expect": 9}, "invalid_argument: ")
	f.err = fmt.Errorf("%w: timeout", keeper.ErrUnavailable)
	h.fails(t, "confirm_torrent_cleanup", map[string]any{"client": "qbit", "group": "given-up", "expect": 9}, "unavailable: ")
	f.err = fmt.Errorf("list: %w", queue.ErrNoDownloader)
	h.fails(t, "confirm_torrent_cleanup", map[string]any{"client": "gone", "group": "given-up", "expect": 9}, "unavailable: ")
}

func TestRedownloadRelease(t *testing.T) {
	h, f := torrentHarness(t)
	f.readd = keeper.Readd{GrabID: 3, DownloadID: 44}
	out := h.ok(t, "redownload_release", map[string]any{"torrentId": 7}, "download 44")
	if f.asked[0] != "redownload 7" || out.Data["grabId"] != float64(3) || out.Data["downloadId"] != float64(44) {
		t.Fatalf("asked %v data %v", f.asked, out.Data)
	}
	f.readd = keeper.Readd{}
	h.ok(t, "redownload_release", map[string]any{"torrentId": 9}, "added to its client again")
	if tool := h.s.byName["redownload_release"]; !tool.Write || tool.Destructive {
		t.Fatal("redownload_release is a write")
	}
	for err, want := range map[error]string{keeper.ErrConflict: "conflict: ", keeper.ErrNoMagnet: "no_magnet: ",
		keeper.ErrNotFound: "not_found: ", fmt.Errorf("%w: down", keeper.ErrUnavailable): "unavailable: "} {
		f.err = err
		h.fails(t, "redownload_release", map[string]any{"torrentId": 7}, want)
	}
	f.err = domain.ModeError{Kind: domain.KindTV, Mode: domain.ModeShadow}
	h.fails(t, "redownload_release", map[string]any{"torrentId": 7}, "refused: tv is shadow")
}

func TestListRedownloadOffers(t *testing.T) {
	h, f := torrentHarness(t)
	f.offers = []keeper.OfferView{{ID: 4, TorrentID: 7, Name: "Show.S01", Item: domain.ItemRef{Kind: domain.KindTV, ID: 12},
		Path: "/tv/Show/e1.mkv", State: keeper.OfferOpen, OfferedAt: seenLast}}
	out := h.ok(t, "list_redownload_offers", nil, "1 offers")
	if f.asked[0] != "offers open" {
		t.Fatalf("asked %v", f.asked)
	}
	o := out.Data["offers"].([]any)[0].(map[string]any)
	if o["id"] != float64(4) || o["torrentId"] != float64(7) || o["name"] != "Show.S01" || o["path"] != "/tv/Show/e1.mkv" ||
		o["state"] != "open" || o["item"].(map[string]any)["kind"] != "tv" {
		t.Fatalf("offer %v", o)
	}
	for _, st := range []string{"accepted", "dismissed", "superseded", "all"} {
		h.ok(t, "list_redownload_offers", map[string]any{"state": st})
	}
	if !reflect.DeepEqual(f.asked[1:], []string{"offers accepted", "offers dismissed", "offers superseded", "offers all"}) {
		t.Fatalf("asked %v", f.asked)
	}
	h.fails(t, "list_redownload_offers", map[string]any{"state": "closed"}, "invalid_argument: state")
	f.err = fmt.Errorf("%w: list", keeper.ErrUnavailable)
	h.fails(t, "list_redownload_offers", nil, "unavailable: ")
	f.err, f.offers = nil, nil
	if out := h.ok(t, "list_redownload_offers", nil, "0 offers"); !reflect.DeepEqual(out.Data["offers"], []any{}) {
		t.Fatalf("none %v", out.Data)
	}
}

func TestAnswerRedownloadOffer(t *testing.T) {
	h, f := torrentHarness(t)
	f.readd = keeper.Readd{GrabID: 3, DownloadID: 44}
	out := h.ok(t, "answer_redownload_offer", map[string]any{"offerId": 4, "answer": "accept"}, "accepted", "download 44")
	if f.asked[0] != "answer 4 true" || out.Data["state"] != "accepted" || out.Data["downloadId"] != float64(44) {
		t.Fatalf("asked %v data %v", f.asked, out.Data)
	}
	out = h.ok(t, "answer_redownload_offer", map[string]any{"offerId": 5, "answer": "dismiss"}, "dismissed")
	if f.asked[1] != "answer 5 false" || out.Data["state"] != "dismissed" || out.Data["downloadId"] != nil {
		t.Fatalf("asked %v data %v", f.asked, out.Data)
	}
	f.readd = keeper.Readd{}
	if out := h.ok(t, "answer_redownload_offer", map[string]any{"offerId": 6, "answer": "accept"}); out.Data["downloadId"] != nil {
		t.Fatalf("a torrent lootarr did not grab starts no download: %v", out.Data)
	}
	h.fails(t, "answer_redownload_offer", map[string]any{"offerId": 4, "answer": "maybe"}, "invalid_argument: answer")
	if len(f.asked) != 3 {
		t.Fatalf("asked %v", f.asked)
	}
	f.err = keeper.ErrOfferClosed
	h.fails(t, "answer_redownload_offer", map[string]any{"offerId": 4, "answer": "accept"}, "conflict: ")
	f.err = keeper.ErrNotFound
	h.fails(t, "answer_redownload_offer", map[string]any{"offerId": 4, "answer": "dismiss"}, "not_found: ")
	if tool := h.s.byName["answer_redownload_offer"]; !tool.Write {
		t.Fatal("answer_redownload_offer is a write")
	}
}

func TestTorrentReadToolsAreReadOnly(t *testing.T) {
	h, _ := torrentHarness(t)
	ro := h.s.NewSession(KeyRead)
	for _, name := range []string{"list_torrent_archive", "get_torrent", "torrent_cleanup", "list_redownload_offers"} {
		if h.s.byName[name].Write {
			t.Errorf("%s is a read tool", name)
		}
	}
	h.callOn(t, ro, "list_torrent_archive", nil)
	for _, name := range []string{"redownload_release", "answer_redownload_offer"} {
		if out := h.callOn(t, ro, name, map[string]any{"torrentId": 7, "offerId": 4, "answer": "accept"}); !out.IsError {
			t.Errorf("%s needs the write scope", name)
		}
	}
}

func TestTorrentToolDescriptionsArePlain(t *testing.T) {
	h, _ := torrentHarness(t)
	for _, name := range []string{"list_torrent_archive", "get_torrent", "torrent_cleanup", "confirm_torrent_cleanup",
		"redownload_release", "list_redownload_offers", "answer_redownload_offer"} {
		tool := h.s.byName[name]
		if tool == nil || tool.Description == "" || tool.Title == "" {
			t.Fatalf("%s is missing or undescribed", name)
		}
	}
	if d := h.s.byName["torrent_cleanup"].Description; !strings.Contains(d, "imported and stopped, given up, stuck and not grabbed by lootarr, finished and not grabbed by lootarr") ||
		!strings.HasSuffix(d, "Reads only.") {
		t.Fatalf("torrent_cleanup: %s", d)
	}
}
