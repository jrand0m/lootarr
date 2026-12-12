// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package configview

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/importer"
	"github.com/jrand0m/lootarr/internal/naming"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
)

type fakeHistory struct {
	entry store.HistoryEntry
	ok    bool
	err   error
	asked []domain.EventType
}

func (h *fakeHistory) Latest(_ context.Context, types ...domain.EventType) (store.HistoryEntry, bool, error) {
	h.asked = types
	return h.entry, h.ok, h.err
}

type mux struct{ *http.ServeMux }

func (m mux) Handle(pattern string, h http.HandlerFunc) { m.ServeMux.HandleFunc(pattern, h) }

func load(t *testing.T, file string, environ ...string) *config.Config {
	t.Helper()
	in := config.Inputs{Environ: environ, Exists: func(p string) bool { return p == "/c.yml" && file != "" },
		ReadFile: func(string) ([]byte, error) { return []byte(file), nil }}
	if file != "" {
		in.Args = []string{"--configFile=/c.yml"}
	}
	c, err := config.Load(in, plugin.NewRegistry())
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func get(t *testing.T, v *View, path string) (int, string) {
	t.Helper()
	m := mux{http.NewServeMux()}
	v.Mount(m)
	rec := httptest.NewRecorder()
	m.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
	return rec.Code, rec.Body.String()
}

func TestStatusShowsTheSourceAndTheLastApply(t *testing.T) {
	cfg := load(t, "log:\n  level: info\n", "LOOTARR_LOG_LEVEL=debug")
	at := time.Unix(1_700_000_000, 0).UTC()
	h := &fakeHistory{ok: true, entry: store.HistoryEntry{ID: 4, Event: domain.Event{EventID: "e1", Type: domain.EvConfigApplyFailed, OccurredAt: at,
		Data: map[string]any{"reason": "invalid", "source": "file", "path": "/c.yml", "error": "bad key"}}}}
	v := New(Deps{Config: func() *config.Config { return cfg }, History: h})
	st, err := v.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.Source.Kind != config.SourceFile || st.Source.Path != "/c.yml" || len(st.Source.Ignored) != 1 || len(st.Warnings) == 0 {
		t.Fatalf("%+v", st)
	}
	if st.LastApply == nil || st.LastApply.Outcome != "failed" || st.LastApply.EventID != "e1" || !st.LastApply.At.Equal(at) ||
		st.LastApply.Detail.Reason != "invalid" || st.LastApply.Detail.Error != "bad key" {
		t.Fatalf("%+v", st.LastApply)
	}
	if len(h.asked) != 2 || h.asked[0] != domain.EvConfigApplied || h.asked[1] != domain.EvConfigApplyFailed {
		t.Fatal(h.asked)
	}
	h.entry.Event.Type = domain.EvConfigApplied
	if st, _ := v.Status(context.Background()); st.LastApply.Outcome != "applied" {
		t.Fatal(st.LastApply)
	}
	h.ok = false
	code, body := get(t, v, "/api/v1/config/status")
	if code != 200 || strings.Contains(body, "lastApply") || !strings.Contains(body, `"kind":"file"`) {
		t.Fatal(code, body)
	}
	h.err = errors.New("db gone")
	if code, body := get(t, v, "/api/v1/config/status"); code != 500 || strings.Contains(body, "db gone") {
		t.Fatal(code, body)
	}
}

func TestStatusOfBuiltInDefaultsHasNoWarnings(t *testing.T) {
	cfg := load(t, "")
	v := New(Deps{Config: func() *config.Config { return cfg }, History: &fakeHistory{}})
	_, body := get(t, v, "/api/v1/config/status")
	if !strings.Contains(body, `"kind":"defaults"`) || !strings.Contains(body, `"warnings":[]`) {
		t.Fatal(body)
	}
}

func TestNamingListsEachShownKindWithItsExamplesAndManagedTemplates(t *testing.T) {
	cfg := load(t, "naming:\n  movie:\n    colon: dash\n    movieFile: \"{Movie Title}\"\nmediaKinds:\n  music:\n    mode: disabled\n  book:\n    mode: shadow\n")
	modes := func(k domain.MediaKind) domain.KindMode { return cfg.MediaKinds[k] }
	rules := map[string]string{importer.RuleRecyclePurge: "dry-run"}
	v := New(Deps{Config: func() *config.Config { return cfg }, History: &fakeHistory{}, Mode: modes,
		RuleMode: func(id string) string { return rules[id] }})
	got := v.Naming()
	var kinds []domain.MediaKind
	for _, k := range got.Kinds {
		kinds = append(kinds, k.Kind)
	}
	if len(kinds) != 3 || kinds[0] != domain.KindTV || kinds[1] != domain.KindMovie || kinds[2] != domain.KindBook {
		t.Fatalf("kinds %v", kinds)
	}
	movie := got.Kinds[1]
	if movie.Colon != "dash" || !movie.Rename || len(movie.Templates) != 2 || movie.Templates[1].Template != "{Movie Title}" ||
		movie.Templates[1].ManagedBy == nil || movie.Templates[1].ManagedBy.Key != "naming.movie.movieFile" || movie.Templates[0].ManagedBy != nil ||
		movie.Templates[0].Label != "Movie folder" || movie.Templates[0].Doc == "" {
		t.Fatalf("%+v", movie)
	}
	if want := naming.Examples("movie", cfg.NamingFor(domain.KindMovie)); len(movie.Examples) != 3 || movie.Examples[1] != want[1] {
		t.Fatalf("%+v", movie.Examples)
	}
	if movie.ColonManagedBy == nil || got.Kinds[0].ColonManagedBy != nil {
		t.Fatal("colon marker")
	}
	tv := got.Kinds[0]
	if len(tv.Templates) != 3 || tv.Templates[1].Field != "seasonFolder" || tv.Templates[1].Template != naming.DefaultSeasonFolder {
		t.Fatalf("%+v", tv.Templates)
	}
	if book := got.Kinds[2]; len(book.Templates) != 3 || book.Templates[0].Field != "authorFolder" || book.Templates[2].Template != naming.DefaultBookFile || len(book.Examples) != 0 {
		t.Fatalf("%+v", book)
	}
	if got.Import.RecycleRules[importer.RuleRecyclePurge] != "dry-run" || got.Import.RecycleDays != 7 {
		t.Fatalf("%+v", got.Import)
	}
	_, body := get(t, v, "/api/v1/naming/examples")
	var decoded NamingView
	if err := json.Unmarshal([]byte(body), &decoded); err != nil || len(decoded.Kinds) != 3 {
		t.Fatal(body, err)
	}
}

func TestNamingMarksRecycleRuleModesTheConfigSets(t *testing.T) {
	cfg := load(t, "automation:\n  rules:\n    recyclepurge:\n      mode: live\n")
	v := New(Deps{Config: func() *config.Config { return cfg }, History: &fakeHistory{},
		Mode: func(domain.MediaKind) domain.KindMode { return domain.ModeActive }, RuleMode: func(string) string { return "live" }})
	got := v.Naming().Import
	if got.ManagedBy[importer.RuleRecyclePurge] == nil || got.ManagedBy[importer.RuleItemDelete] != nil {
		t.Fatalf("%+v", got.ManagedBy)
	}
}
