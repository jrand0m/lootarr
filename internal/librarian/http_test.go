// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package librarian

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/testkit"
)

func decode[T any](t *testing.T, body string) T {
	t.Helper()
	var v T
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		t.Fatalf("%v: %s", err, body)
	}
	return v
}

type page struct {
	Items      []domain.UnmappedEntry `json:"items"`
	NextCursor string                 `json:"nextCursor"`
}

func TestListAndSummaryRoutes(t *testing.T) {
	f := newFixture(t)
	a := f.file(f.movies, "Dockside (2026)/Dockside.2026.mkv")
	b := f.file(f.movies, "Dockside (2026)/Unknown.mkv")
	c := f.file(f.tv, "Show/Show - S01E01.mkv")
	srv := testkit.Serve(t, func(m testkit.Mux) { f.svc.Mount(m) })

	code, body := testkit.Do(t, srv, "GET", "/api/v1/library/unmapped/summary", "")
	if code != http.StatusOK || !strings.Contains(body, `"lastScan":null`) || !strings.Contains(body, `"scanning":false`) {
		t.Fatalf("%d %s", code, body)
	}
	f.scan()
	start := f.now.Add(-2 * time.Second)
	f.job = &domain.JobState{Name: ScanJob, Running: true, LastStart: &start, LastFinish: &f.now, LastResult: domain.JobOK}
	_, body = testkit.Do(t, srv, "GET", "/api/v1/library/unmapped/summary", "")
	sum := decode[Summary](t, body)
	if sum.Count != 3 || sum.ByConfidence["high"] != 2 || sum.ByConfidence["none"] != 1 || !sum.Scanning || sum.LastScan == nil ||
		sum.LastScan.TookMS != 2000 || sum.LastScan.Result != domain.JobOK || len(sum.Roots) != 2 || sum.Roots[0].Count != 2 || !sum.Roots[0].Available {
		t.Errorf("summary %s", body)
	}

	_, body = testkit.Do(t, srv, "GET", "/api/v1/library/unmapped?limit=2", "")
	p := decode[page](t, body)
	if len(p.Items) != 2 || p.Items[0].Path != a || p.Items[1].Path != b || p.NextCursor == "" || !p.Items[0].Available {
		t.Fatalf("first page %s", body)
	}
	_, body = testkit.Do(t, srv, "GET", "/api/v1/library/unmapped?limit=2&cursor="+p.NextCursor, "")
	if p := decode[page](t, body); len(p.Items) != 1 || p.Items[0].Path != c {
		t.Errorf("second page %s", body)
	}
	for q, want := range map[string]int{
		"kind=tv": 1, "confidence=high": 2, "confidence=none": 1, "ignored=true": 0, "q=unknown": 1,
		"root=" + url.QueryEscape(f.tv): 1, "folder=" + url.QueryEscape("Dockside (2026)") + "&root=" + url.QueryEscape(f.movies): 2,
	} {
		if _, body := testkit.Do(t, srv, "GET", "/api/v1/library/unmapped?"+q, ""); len(decode[page](t, body).Items) != want {
			t.Errorf("%s: %s", q, body)
		}
	}
	f.svc.d.Probe = func(string) error { return errors.New("gone") }
	_, body = testkit.Do(t, srv, "GET", "/api/v1/library/unmapped", "")
	if p := decode[page](t, body); p.Items[0].Available {
		t.Error("availability is read at request time")
	}
	if code, _ := testkit.Do(t, srv, "GET", "/api/v1/library/unmapped?limit=0", ""); code != http.StatusBadRequest {
		t.Errorf("bad limit %d", code)
	}
}

func TestCandidatesRoute(t *testing.T) {
	f := newFixture(t)
	f.catalog.Movies = append(f.catalog.Movies, domain.Movie{ID: 2, Title: "Dockside Again", Year: 2030}, domain.Movie{ID: 3, Title: "Elsewhere"})
	p := f.file(f.movies, "Dockside.2026.mkv")
	f.scan()
	srv := testkit.Serve(t, func(m testkit.Mux) { f.svc.Mount(m) })
	code, body := testkit.Do(t, srv, "GET", fmt.Sprintf("/api/v1/library/unmapped/%d/candidates?q=dock", f.entry(p).ID), "")
	list := decode[[]domain.Suggestion](t, body)
	if code != http.StatusOK || len(list) != 2 || list[0].Confidence != domain.ConfidenceHigh || list[1].Label != "Dockside Again (2030)" {
		t.Fatalf("%d %s", code, body)
	}
	if code, _ := testkit.Do(t, srv, "GET", "/api/v1/library/unmapped/999/candidates", ""); code != http.StatusNotFound {
		t.Errorf("unknown id %d", code)
	}
	if code, _ := testkit.Do(t, srv, "GET", "/api/v1/library/unmapped/x/candidates", ""); code != http.StatusBadRequest {
		t.Errorf("bad id %d", code)
	}
}

func TestAdoptAndIgnoreRoutes(t *testing.T) {
	f := newFixture(t)
	p := f.file(f.movies, "Dockside.2026.mkv")
	q := f.file(f.movies, "Other.mkv")
	f.scan()
	srv := testkit.Serve(t, func(m testkit.Mux) { f.svc.Mount(m) })
	idQ := f.entry(q).ID
	code, body := testkit.Do(t, srv, "POST", "/api/v1/library/unmapped/ignore", fmt.Sprintf(`{"ids":[%d],"ignored":true}`, idQ))
	if code != http.StatusOK || body != fmt.Sprintf(`{"results":[{"id":%d,"ignored":true}]}`, idQ)+"\n" {
		t.Fatalf("ignore %d %q", code, body)
	}
	code, body = testkit.Do(t, srv, "POST", "/api/v1/library/unmapped/adopt", fmt.Sprintf(`{"entries":[{"id":%d}],"replace":false}`, f.entry(p).ID))
	if code != http.StatusOK || !strings.Contains(body, `"outcome":"adopted"`) || !strings.Contains(body, `"items":[{"ref":{"kind":"movie","id":1}`) {
		t.Fatalf("adopt %d %s", code, body)
	}
	for path, bad := range map[string]string{
		"adopt":   `{"entries":[]}`,
		"adopt ":  `{"entries":[{"id":1,"items":[{"kind":"game","id":1}]}]}`,
		"adopt.":  `{"entries":[{"id":1,"items":[{"kind":"movie","id":0}]}]}`,
		"ignore":  `{"ids":[]}`,
		"ignore.": `{"nope":1}`,
	} {
		route := "/api/v1/library/unmapped/" + strings.Trim(path, " .")
		if code, body := testkit.Do(t, srv, "POST", route, bad); code != http.StatusBadRequest {
			t.Errorf("%s %s: %d %s", route, bad, code, body)
		}
	}
	if code, _ := testkit.Do(t, srv, "POST", "/api/v1/library/unmapped/adopt", `{"entries":[{}]}`+strings.Repeat(" ", 1)); code != http.StatusOK {
		t.Errorf("an unknown entry answers per entry: %d", code)
	}
}
