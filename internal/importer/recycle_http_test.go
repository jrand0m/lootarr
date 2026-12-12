// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package importer

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/testkit"
)

func (x recycleFix) serve(t *testing.T) func(method, path, body string) (int, string) {
	t.Helper()
	srv := testkit.Serve(t, func(m testkit.Mux) { x.e.svc.Mount(m) })
	return func(method, path, body string) (int, string) { return testkit.Do(t, srv, method, path, body) }
}

func TestRecycleListHTTP(t *testing.T) {
	x := recycleFixture(t)
	do := x.serve(t)
	code, body := do("GET", "/api/v1/library/recycle?reason=upgrade-replaced&kind=movie&q=example&availability=available", "")
	var page struct {
		Items []RecycledFile `json:"items"`
	}
	if code != 200 || json.Unmarshal([]byte(body), &page) != nil || len(page.Items) != 1 || page.Items[0].ID != x.action ||
		!strings.Contains(body, `"originalPath"`) || !strings.Contains(body, `"expiresAt"`) {
		t.Fatalf("%d %s", code, body)
	}
	for _, q := range []string{"reason=item-deleted", "kind=tv", "q=nothing", "availability=gone"} {
		if code, body := do("GET", "/api/v1/library/recycle?"+q, ""); code != 200 || !strings.Contains(body, `"items":[]`) {
			t.Errorf("%s: %d %s", q, code, body)
		}
	}
	for _, q := range []string{"limit=0", "limit=900", "cursor=-1", "cursor=x"} {
		if code, _ := do("GET", "/api/v1/library/recycle?"+q, ""); code != 400 {
			t.Errorf("%s: %d", q, code)
		}
	}
	if code, body := do("GET", "/api/v1/library/recycle/summary", ""); code != 200 || !strings.Contains(body, `"count":1`) ||
		!strings.Contains(body, `"size":4`) || !strings.Contains(body, `"purgeMode":"live"`) || !strings.Contains(body, `"keepDays":7`) {
		t.Fatalf("summary %d %s", code, body)
	}
}

func TestRestoreHTTP(t *testing.T) {
	x := recycleFixture(t)
	do := x.serve(t)
	id := strconv.FormatInt(x.action, 10)
	x.newer(t)
	cases := []struct {
		path, body string
		code       int
		want       string
	}{
		{"/api/v1/library/recycle/x/restore", "", 400, "invalid"},
		{"/api/v1/library/recycle/" + id + "/restore", "{", 400, "bad_request"},
		{"/api/v1/library/recycle/" + id + "/restore", `{"other":1}`, 400, "bad_request"},
		{"/api/v1/library/recycle/999/restore", "", 404, "not_found"},
		{"/api/v1/library/recycle/" + id + "/restore", `{"replace":false}`, 409, "occupied"},
	}
	for _, c := range cases {
		if code, body := do("POST", c.path, c.body); code != c.code || !strings.Contains(body, c.want) {
			t.Errorf("%s %s: %d %s", c.path, c.body, code, body)
		}
	}
	code, body := do("POST", "/api/v1/library/recycle/"+id+"/restore", `{"replace":true}`)
	if code != 200 || !strings.Contains(body, `"relinked":true`) || !strings.Contains(body, `"replaced":`) || !strings.Contains(body, `"Example Movie"`) {
		t.Fatalf("restore %d %s", code, body)
	}
	if code, body := do("POST", "/api/v1/library/recycle/"+id+"/restore", ""); code != 409 || !strings.Contains(body, "state_changed") {
		t.Errorf("again: %d %s", code, body)
	}
}

func TestRestoreHTTPConflicts(t *testing.T) {
	x := recycleFixture(t)
	do := x.serve(t)
	id := strconv.FormatInt(x.action, 10)
	x.e.svc.d.Modes = func(domain.MediaKind) domain.KindMode { return domain.ModeShadow }
	if code, body := do("POST", "/api/v1/library/recycle/"+id+"/restore", ""); code != 409 || !strings.Contains(body, "kind_inactive") {
		t.Errorf("shadow: %d %s", code, body)
	}
	x.e.svc.d.Modes = nil
	other := recycleInto(t, x, x.e.lib+"/unmounted")
	x.e.svc.d.Roots = func() []string { return []string{x.e.lib + "/unmounted", x.e.lib} }
	if code, body := do("POST", "/api/v1/library/recycle/"+strconv.FormatInt(other, 10)+"/restore", ""); code != 409 || !strings.Contains(body, "unavailable") {
		t.Errorf("unavailable: %d %s", code, body)
	}
}

func TestPurgeHTTP(t *testing.T) {
	x := recycleFixture(t)
	do := x.serve(t)
	many := make([]string, MaxBatch+1)
	for i := range many {
		many[i] = "1"
	}
	for _, body := range []string{"", `{"ids":[]}`, `{"ids":[` + strings.Join(many, ",") + `]}`, `{"ids":"x"}`} {
		if code, _ := do("POST", "/api/v1/library/recycle/purge", body); code != 400 {
			t.Errorf("%q: %d", body, code)
		}
	}
	code, body := do("POST", "/api/v1/library/recycle/purge", `{"ids":[`+strconv.FormatInt(x.action, 10)+`,77]}`)
	if code != 200 || !strings.Contains(body, `"outcome":"purged"`) || !strings.Contains(body, `"outcome":"not-found"`) {
		t.Fatalf("%d %s", code, body)
	}
}
