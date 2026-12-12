// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package queue

import (
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/testkit"
)

func TestTheQueueListSaysWhichDownloadsNeedTheOwner(t *testing.T) {
	e := newEnv(t)
	d := e.grab(t, "aaa")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(e.st.Queue().Reassign(ctx, d.ID, domain.KindMovie, "radarr", d.Links))
	e.grab(t, "bbb")
	srv := testkit.Serve(t, func(m testkit.Mux) { e.svc.Mount(m) })
	code, body := testkit.Do(t, srv, "GET", "/api/v1/queue", "")
	if code != 200 || strings.Count(body, `"attention"`) != 1 ||
		!strings.Contains(body, `"attention":{"reason":"foreign-category","message":"In the client's “radarr” category; lootarr files movies under “movies”","assignable":true}`) {
		t.Fatalf("%d %s", code, body)
	}
}

func TestOwnCategoryNeedsAKindAndAClient(t *testing.T) {
	e := newEnv(t)
	d := store.StoredDownload{Download: domain.Download{Downloader: "qb", Kind: domain.KindTV}}
	if got := e.svc.ownCategory(d); got != "tv" {
		t.Fatal(got)
	}
	d.Kind = ""
	if got := e.svc.ownCategory(d); got != "" {
		t.Fatal(got)
	}
	d.Kind, d.Downloader = domain.KindTV, "gone"
	if got := e.svc.ownCategory(d); got != "" {
		t.Fatal(got)
	}
}
