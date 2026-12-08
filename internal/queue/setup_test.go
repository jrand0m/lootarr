// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package queue

import (
	"database/sql"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/handle"
	"github.com/jrand0m/lootarr/internal/plugin"
)

func TestSetupWarnings(t *testing.T) {
	roots := []string{"/media/tv", "/media/movies/"}
	cases := []struct {
		name string
		cs   plugin.ClientSetup
		want []string // one substring per expected warning, in order
	}{
		{"clean", plugin.ClientSetup{SavePaths: []string{"/downloads", "/media/tvshows"}}, nil},
		{"removes at a limit", plugin.ClientSetup{RemovesAtLimit: "ratio 2"}, []string{"ratio 2"}},
		{"saves inside a root folder", plugin.ClientSetup{SavePaths: []string{"/downloads", "/media/tv/incoming"}},
			[]string{"/media/tv/incoming"}},
		{"saves into a root folder itself", plugin.ClientSetup{SavePaths: []string{"/media/movies"}}, []string{"/media/movies"}},
		{"both", plugin.ClientSetup{RemovesAtLimit: "ratio 1", SavePaths: []string{"/media/tv"}}, []string{"ratio 1", "/media/tv"}},
	}
	for _, tc := range cases {
		got := SetupWarnings("qB", tc.cs, roots)
		if len(got) != len(tc.want) {
			t.Fatalf("%s: %q, want %d warnings", tc.name, got, len(tc.want))
		}
		for i, w := range tc.want {
			if !strings.Contains(got[i], w) || !strings.Contains(got[i], "qB") {
				t.Errorf("%s: %q lacks %q", tc.name, got[i], w)
			}
		}
	}
}

// handlesOf are the handles of the stored downloads, by client id.
func handlesOf(t *testing.T, e *env) map[string]string {
	t.Helper()
	list, err := e.st.Queue().Downloads(ctx, domain.StateQueued, domain.StateDownloading)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, d := range list {
		out[strings.ToLower(d.DownloadID)] = d.Handle
	}
	return out
}

func TestEveryWayADownloadArrivesGivesItAHandle(t *testing.T) {
	e := newEnv(t)
	e.grab(t, "aa")
	payload := plugin.Payload{Kind: "magnet", URL: "magnet:?xt=urn:btih:bb"}
	req := func(hash string) GrabRequest {
		return GrabRequest{Kind: domain.KindMovie, Items: []domain.EventItem{movie}, Release: release(hash),
			Decision: domain.Decision{Accepted: true}, Origin: domain.OriginAutomatic}
	}
	hinted := req("bb")
	hinted.Payload = &payload
	held := req("dd")
	held.Downloader, held.Held = "qb", "DD"
	for _, r := range []GrabRequest{hinted, held} {
		if _, err := e.svc.Grab(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.svc.AddURL(ctx, URLRequest{Kind: domain.KindMovie, Items: []domain.EventItem{movie}, URL: "magnet:?xt=urn:btih:cc&dn=Example"}); err != nil {
		t.Fatal(err)
	}
	got := handlesOf(t, e)
	seen := map[string]bool{}
	for id, h := range got {
		if _, ok := handle.Parse(h); !ok || seen[h] {
			t.Fatalf("%s has no handle of its own: %v", id, got)
		}
		seen[h] = true
	}
	if len(seen) != 4 {
		t.Fatalf("a grab, a hinted grab, a URL and a held torrent: %v", got)
	}
}

func TestStartGivesOlderDownloadsTheirHandles(t *testing.T) {
	e := newEnv(t)
	e.grab(t, "aa")
	kept := handlesOf(t, e)["aa"]
	e.grab(t, "bb")
	if err := e.st.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE downloads SET handle = NULL WHERE lower(download_id) = 'bb'`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Start(ctx); err != nil {
		t.Fatal(err)
	}
	got := handlesOf(t, e)
	if got["aa"] != kept || got["bb"] == "" || got["bb"] == kept {
		t.Fatalf("a handle for the row without one, the others kept: %v (was %s)", got, kept)
	}
	if e.jobs.interval == 0 {
		t.Fatal("start sets the poll cadence")
	}
	if err := e.svc.Start(ctx); err != nil || handlesOf(t, e)["bb"] != got["bb"] {
		t.Fatal("a second start changes nothing")
	}
}
