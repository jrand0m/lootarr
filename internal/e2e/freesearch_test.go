// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package e2e

import (
	"bufio"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/testkit"
)

// freeSearch runs a free search and returns its stream, line by line.
func (s *stack) freeSearch(t *testing.T, query string) []map[string]json.RawMessage {
	t.Helper()
	code, body := s.call(t, "GET", "/api/v1/search/releases?"+query, "")
	if code != 200 {
		t.Fatalf("free search: %d %s", code, body)
	}
	var lines []map[string]json.RawMessage
	sc := bufio.NewScanner(strings.NewReader(body))
	for sc.Scan() {
		var l map[string]json.RawMessage
		if err := json.Unmarshal(sc.Bytes(), &l); err != nil {
			t.Fatalf("line %q: %v", sc.Text(), err)
		}
		lines = append(lines, l)
	}
	return lines
}

// foundRelease is the id of the first release the stream found, after the
// indexer's progress said it answered.
func foundRelease(t *testing.T, lines []map[string]json.RawMessage) string {
	t.Helper()
	var states []string
	id := ""
	for _, l := range lines {
		if raw, ok := l["source"]; ok {
			var o struct{ State string }
			_ = json.Unmarshal(raw, &o)
			states = append(states, o.State)
		}
		if raw, ok := l["record"]; ok && id == "" {
			var r struct {
				Release struct{ ID, Title string }
			}
			_ = json.Unmarshal(raw, &r)
			if r.Release.Title == releaseTitle {
				id = r.Release.ID
			}
		}
	}
	if id == "" || strings.Join(states, ",") != "pending,ok" {
		t.Fatalf("free search found %q with progress %v", id, states)
	}
	if _, ok := lines[len(lines)-1]["summary"]; !ok {
		t.Fatalf("the stream does not end with its summary: %v", lines[len(lines)-1])
	}
	return id
}

// decideFor decides a found release for the library movie and returns the grab call.
func (s *stack) decideFor(t *testing.T, releaseID string) (path, body string) {
	t.Helper()
	code, out := s.call(t, "POST", "/api/v1/search/decisions", `{"releaseId":"`+releaseID+`","item":{"kind":"movie","id":1}}`)
	var answer struct {
		Decision struct {
			Decision struct{ Accepted bool }
		}
		Grab struct {
			Path string
			Body json.RawMessage
		}
	}
	if err := json.Unmarshal([]byte(out), &answer); code != 200 || err != nil || !answer.Decision.Decision.Accepted {
		t.Fatalf("decision: %d %s", code, out)
	}
	return answer.Grab.Path, string(answer.Grab.Body)
}

func TestFreeSearchGrabsForALibraryMovie(t *testing.T) {
	s := start(t, []string{"movie.mkv"})
	if code, body := s.call(t, "POST", "/api/v1/movies", `{"tmdbId":550,"searchNow":false}`); code != 201 {
		t.Fatalf("add movie: %d %s", code, body)
	}
	id := foundRelease(t, s.freeSearch(t, "q=Example+Movie&kind=movie"))
	path, body := s.decideFor(t, id)
	if path != "/api/v1/grabs" {
		t.Fatalf("grab path %q", path)
	}
	if code, out := s.call(t, "POST", path, body); code != 201 {
		t.Fatalf("grab: %d %s", code, out)
	}
	testkit.Eventually(t, 10*time.Second, "the downloader holds the grab", func() bool { return s.qb.added(infoHash) })
	// the download belongs to the movie: it is imported into the movie's folder
	testkit.Eventually(t, chainTimeout, "import.completed in history", func() bool { return has(s.history(t), "import.completed") })
	if _, out := s.call(t, "GET", "/api/v1/movies/1", ""); !strings.Contains(out, `"fileId":1`) {
		t.Fatalf("the movie lacks its file: %s", out)
	}
	if !has(s.history(t), "grab.sent") {
		t.Fatalf("history lacks the grab: %v", s.history(t))
	}
}

func TestFreeSearchGrabInShadowModeIsRecorded(t *testing.T) {
	s := startIn(t, domain.ModeShadow, []string{"movie.mkv"})
	if code, body := s.call(t, "POST", "/api/v1/movies", `{"tmdbId":550,"searchNow":false}`); code != 201 {
		t.Fatalf("add movie: %d %s", code, body)
	}
	id := foundRelease(t, s.freeSearch(t, "q=Example+Movie"))
	path, body := s.decideFor(t, id)
	if code, out := s.call(t, "POST", path, body); code != 409 || !strings.Contains(out, `"shadowed"`) {
		t.Fatalf("grab in shadow mode: %d %s", code, out)
	}
	testkit.Eventually(t, 5*time.Second, "decision.shadowed in history", func() bool { return has(s.history(t), "decision.shadowed") })
	if s.qb.added(infoHash) {
		t.Fatal("shadow mode sent the grab to the downloader")
	}
}
