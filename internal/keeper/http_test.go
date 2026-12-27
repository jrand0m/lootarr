// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package keeper

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/queue"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/testkit"
)

type step struct {
	method, path, body string
	code               int
	has, hasNot        string
}

func (e *env) serve() *httptest.Server {
	return testkit.Serve(e.t, func(m testkit.Mux) { e.svc.Mount(m) })
}

func run(t *testing.T, srv *httptest.Server, steps []step) {
	t.Helper()
	for _, s := range steps {
		code, body := testkit.Do(t, srv, s.method, s.path, s.body)
		if code != s.code || !strings.Contains(body, s.has) || s.hasNot != "" && strings.Contains(body, s.hasNot) {
			t.Errorf("%s %s: %d %s", s.method, s.path, code, body)
		}
	}
}

func TestTheArchiveRoutes(t *testing.T) {
	e := newEnv(t)
	mine := e.addTorrent("Mine", plugin.SeedActive, map[string]string{"Mine/a.mkv": "aaaa"})
	d := e.download(mine, domain.StateDownloading, domain.KindMovie)
	hand := e.addTorrent("Hand", plugin.SeedActive, map[string]string{"Hand/b.mkv": "bbbb"})
	e.client.exports[hand.hash] = nil
	e.manual()
	e.sync()
	m, h := e.record(mine).ID, e.record(hand).ID
	srv := e.serve()
	run(t, srv, []step{
		{"GET", "/api/v1/torrents", "", 200, `"infoHash":"` + mine.hash, "magnet"},
		{"GET", "/api/v1/torrents?grabbed=true", "", 200, fmt.Sprintf(`"downloadId":%d`, d.ID), hand.hash},
		{"GET", "/api/v1/torrents?grabbed=false&inClient=true&q=han&client=qb", "", 200, `"grabbed":false`, mine.hash},
		{"GET", "/api/v1/torrents?limit=1", "", 200, `"nextCursor":"`, ""},
		{"GET", "/api/v1/torrents?grabbed=maybe", "", 400, "invalid", ""},
		{"GET", "/api/v1/torrents?inClient=maybe", "", 400, "invalid", ""},
		{"GET", "/api/v1/torrents?limit=0", "", 400, "invalid", ""},
		{"GET", "/api/v1/torrents?limit=x", "", 400, "invalid", ""},
		{"GET", "/api/v1/torrents?cursor=junk", "", 400, "invalid", ""},
		{"GET", fmt.Sprintf("/api/v1/torrents/%d", m), "", 200, `"magnet":"magnet:?xt=urn:btih:` + mine.hash, ""},
		{"GET", fmt.Sprintf("/api/v1/torrents/%d", m), "", 200, fmt.Sprintf(`"download":{"id":%d,"state":"downloading"}`, d.ID), ""},
		{"GET", fmt.Sprintf("/api/v1/torrents/%d", m), "", 200, `"files":[{"p":"Mine/a.mkv","s":4}]`, ""},
		{"GET", fmt.Sprintf("/api/v1/torrents/%d", h), "", 200, `"metadata":"none"`, `"download"`},
		{"GET", "/api/v1/torrents/999", "", 404, "not_found", ""},
		{"GET", "/api/v1/torrents/x", "", 400, "invalid", ""},
		{"GET", fmt.Sprintf("/api/v1/torrents/%d/metadata", h), "", 404, "not_found", ""},
		{"GET", "/api/v1/torrents/x/metadata", "", 400, "invalid", ""},
		{"DELETE", fmt.Sprintf("/api/v1/torrents/%d", h), "", 409, "conflict", ""},
		{"DELETE", "/api/v1/torrents/x", "", 400, "invalid", ""},
	})
	resp, err := http.Get(srv.URL + fmt.Sprintf("/api/v1/torrents/%d/metadata", m))
	must(t, err)
	_ = resp.Body.Close()
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "application/x-bittorrent" ||
		!strings.Contains(resp.Header.Get("Content-Disposition"), ".torrent") {
		t.Fatalf("metadata: %d %v", resp.StatusCode, resp.Header)
	}
	e.client.snaps = nil
	e.now = e.now.Add(time.Hour)
	e.sync()
	run(t, srv, []step{
		{"DELETE", fmt.Sprintf("/api/v1/torrents/%d", h), "", 204, "", ""},
		{"GET", fmt.Sprintf("/api/v1/torrents/%d", h), "", 404, "", ""},
	})
}

func TestARecordsJSONShape(t *testing.T) {
	done := t0.Add(-time.Hour)
	rm := &store.TorrentRemoval{At: t0, Reason: "r", Cause: "cleanup", By: "user", FilesRemoved: 1, FilesKept: 2}
	rec := store.TorrentRecord{ID: 3, Client: "qb", InfoHash: "ab", Name: "N", Size: 9, Category: "movies", Magnet: "magnet:?x",
		Private: true, Trackers: []string{"udp://t"}, Phase: "stopped", CompletedOn: &done, DownloadID: 4, FirstSeen: t0,
		LastSeen: t0, InClient: true, Metadata: store.MetaStored, Verdict: "in-library", Removal: rm}
	b, err := json.Marshal(recordOf(rec))
	must(t, err)
	want := `{"id":3,"client":"qb","infoHash":"ab","name":"N","size":9,"category":"movies","private":true,"trackers":["udp://t"],` +
		`"phase":"stopped","completedOn":"2026-12-09T11:00:00Z","grabbed":true,"downloadId":4,"firstSeen":"2026-12-09T12:00:00Z",` +
		`"lastSeen":"2026-12-09T12:00:00Z","inClient":true,"metadata":"stored","verdict":"in-library","removal":{"at":"2026-12-09T12:00:00Z",` +
		`"reason":"r","cause":"cleanup","by":"user","filesRemoved":1,"filesKept":2}}`
	if string(b) != want {
		t.Fatalf("got  %s\nwant %s", b, want)
	}
	b, err = json.Marshal(recordOf(store.TorrentRecord{ID: 3}))
	must(t, err)
	if !strings.Contains(string(b), `"grabbed":false`) || strings.Contains(string(b), "downloadId") ||
		strings.Contains(string(b), "removal") || strings.Contains(string(b), "completedOn") || !strings.Contains(string(b), `"trackers":[]`) {
		t.Fatalf("bare: %s", b)
	}
}

func TestTheCleanupRoutes(t *testing.T) {
	e := newEnv(t)
	e.mixed()
	srv := e.serve()
	run(t, srv, []step{
		{"GET", "/api/v1/torrents/cleanup?client=qb", "", 200, `"key":"imported-stopped"`, ""},
		{"GET", "/api/v1/torrents/cleanup?client=qb&check=1", "", 200, `"checking":0`, ""},
		{"GET", "/api/v1/torrents/cleanup", "", 400, "invalid", ""},
		{"GET", "/api/v1/torrents/cleanup?client=other", "", 503, "unavailable", ""},
		{"POST", "/api/v1/torrents/cleanup/finished-untracked", `{"client":"qb","expect":5}`, 409,
			`"removable":1`, ""},
		{"POST", "/api/v1/torrents/cleanup/finished-untracked", `{"client":"qb","expect":5}`, 409, `"cleanup_changed"`, ""},
		{"POST", "/api/v1/torrents/cleanup/everything", `{"client":"qb","expect":1}`, 404, "not_found", ""},
		{"POST", "/api/v1/torrents/cleanup/given-up", `{"bad":1}`, 400, "", ""},
		{"POST", "/api/v1/torrents/cleanup/given-up", `{"client":"other","expect":1}`, 503, "", ""},
		{"POST", "/api/v1/torrents/cleanup/finished-untracked", `{"client":"qb","expect":1,"only":[]}`, 200,
			`"outcome":"removed-kept-files"`, ""},
	})
	code, body := testkit.Do(t, srv, "POST", "/api/v1/torrents/cleanup/finished-untracked", `{"client":"qb","expect":3}`)
	var answer struct {
		Removable int `json:"removable"`
		Error     struct {
			Code      string `json:"code"`
			Removable int    `json:"removable"`
		} `json:"error"`
	}
	must(t, json.Unmarshal([]byte(body), &answer))
	if code != 409 || answer.Removable != 0 || answer.Error.Code != "cleanup_changed" {
		t.Fatalf("%d %s", code, body)
	}
}

func TestTheOfferAndRedownloadRoutes(t *testing.T) {
	e := newEnv(t)
	tr, f := e.imported(domain.StateImported)
	e.missing(f.Path, "missing", movie7, domain.ItemRef{Kind: domain.KindMovie, ID: 8})
	open := e.offers("open")
	srv := e.serve()
	id := e.record(tr).ID
	run(t, srv, []step{
		{"GET", "/api/v1/torrents/offers", "", 200, `[{"id":`, ""},
		{"GET", "/api/v1/torrents/offers?state=open", "", 200, `"state":"open"`, ""},
		{"GET", "/api/v1/torrents/offers?state=all", "", 200, `"torrentId":`, ""},
		{"GET", "/api/v1/torrents/offers?state=accepted", "", 200, `[]`, ""},
		{"GET", "/api/v1/torrents/offers?state=bogus", "", 400, "invalid", ""},
		{"POST", fmt.Sprintf("/api/v1/torrents/offers/%d/dismiss", open[0].ID), "", 204, "", ""},
		{"POST", fmt.Sprintf("/api/v1/torrents/offers/%d/accept", open[0].ID), "", 409, "offer_closed", ""},
		{"POST", fmt.Sprintf("/api/v1/torrents/offers/%d/accept", open[1].ID), "", 200, `"grabId":`, ""},
		{"POST", fmt.Sprintf("/api/v1/torrents/offers/%d/explode", open[1].ID), "", 404, "not_found", ""},
		{"POST", "/api/v1/torrents/offers/999/accept", "", 404, "not_found", ""},
		{"POST", "/api/v1/torrents/offers/x/accept", "", 400, "invalid", ""},
		{"POST", fmt.Sprintf("/api/v1/torrents/%d/redownload", id), "", 200, `"downloadId":`, ""},
		{"POST", fmt.Sprintf("/api/v1/torrents/%d/explode", id), "", 404, "not_found", ""},
		{"POST", "/api/v1/torrents/x/redownload", "", 400, "invalid", ""},
		{"POST", "/api/v1/torrents/999/redownload", "", 404, "not_found", ""},
	})
	e.client.snaps = append(e.client.snaps, plugin.Snapshot{DownloadID: tr.hash})
	run(t, srv, []step{{"POST", fmt.Sprintf("/api/v1/torrents/%d/redownload", id), "", 409, "conflict", ""}})
}

func TestErrorsMapToStatuses(t *testing.T) {
	for _, tc := range []struct {
		err  error
		code int
		name string
	}{
		{ErrNotFound, 404, "not_found"}, {ErrUnknownGroup, 404, "not_found"}, {ErrConflict, 409, "conflict"},
		{ErrOfferClosed, 409, "offer_closed"}, {ErrNoMagnet, 422, "no_magnet"}, {ErrUnavailable, 503, "unavailable"},
		{store.ErrBadCursor, 400, "invalid"}, {queue.ErrNoDownloader, 503, "no_downloader"},
		{domain.ModeError{}, 409, "kind_mode"}, {domain.StorageAwayError{}, 503, "storage_away"}, {errors.New("disk"), 500, "internal"},
		{fmt.Errorf("wrapped: %w", ErrNoMagnet), 422, "no_magnet"},
	} {
		w := httptest.NewRecorder()
		writeErr(w, tc.err)
		if w.Code != tc.code || !strings.Contains(w.Body.String(), `"`+tc.name+`"`) {
			t.Errorf("%v: %d %s", tc.err, w.Code, w.Body.String())
		}
	}
}

func TestTheCleanupIsCheckedOnlyWhenAsked(t *testing.T) {
	for q, want := range map[string]string{"": `"checking":5`, "&check=1": `"checking":0`, "&check=true": `"checking":0`} {
		e := newEnv(t)
		e.mixed()
		if _, body := testkit.Do(t, e.serve(), "GET", "/api/v1/torrents/cleanup?client=qb"+q, ""); !strings.Contains(body, want) {
			t.Errorf("%q: %s", q, body)
		}
	}
}

func TestARefusedRequestAnswersOnlyItsError(t *testing.T) {
	e := newEnv(t)
	srv := e.serve()
	for _, path := range []string{"/api/v1/torrents/x", "/api/v1/torrents/x/metadata"} {
		code, body := testkit.Do(t, srv, "GET", path, "")
		var answer map[string]any
		if err := json.Unmarshal([]byte(body), &answer); code != 400 || err != nil {
			t.Errorf("%s: %d %s (%v)", path, code, body, err)
		}
	}
	if code, body := testkit.Do(t, srv, "GET", "/api/v1/torrents?limit=200", ""); code != 200 {
		t.Errorf("the largest page: %d %s", code, body)
	}
}
