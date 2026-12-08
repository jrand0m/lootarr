// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package profiles

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
)

type memPrefs struct {
	mu sync.Mutex
	m  map[string]string
}

func (p *memPrefs) Get(_ context.Context, k string) (string, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	v, ok := p.m[k]
	return v, ok, nil
}

func (p *memPrefs) Set(_ context.Context, k, v string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.m[k] = v
	return nil
}

func TestDefaultProfilePreference(t *testing.T) {
	ctx := context.Background()
	repo := newRepo()
	s, _ := newService(t, repo, nil)
	if s.DefaultKey(ctx, domain.KindMovie) != "hd1080p" {
		t.Fatal("built-in default without a store")
	}
	if _, err := s.SetDefaults(ctx, DefaultRequest{}); err == nil {
		t.Fatal("saving without a store must fail")
	}
	s.d.Prefs = &memPrefs{m: map[string]string{}}
	f, _ := s.CreateFormat(ctx, ps5Format)
	tvOnly := ps5Profile(f.Key)
	tvOnly.Name, tvOnly.Kinds = "TV only", []domain.MediaKind{domain.KindTV}
	if _, err := s.CreateProfile(ctx, tvOnly); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateProfile(ctx, ps5Profile(f.Key)); err != nil {
		t.Fatal(err)
	}
	mine := "highps5"
	got, err := s.SetDefaults(ctx, DefaultRequest{TV: &mine, Movie: &mine})
	if err != nil || got.TV != mine || got.Movie != mine {
		t.Fatalf("%+v %v", got, err)
	}
	rows, _ := s.Profiles(ctx, domain.KindMovie)
	for _, r := range rows {
		if r.Key == "hd1080p" && len(r.Default) != 0 || r.Key == mine && !slices.Contains(r.Default, domain.KindMovie) {
			t.Errorf("row %s default %v", r.Key, r.Default)
		}
	}
	tv := "tvonly"
	var inv InvalidError
	if _, err := s.SetDefaults(ctx, DefaultRequest{Movie: &tv}); !errors.As(err, &inv) || inv.Errs[0].Path != "movie" {
		t.Fatalf("a TV-only profile for movies: %v", err)
	}
	empty := ""
	if got, _ := s.SetDefaults(ctx, DefaultRequest{Movie: &empty}); got.Movie != "hd1080p" || got.TV != mine {
		t.Fatalf("reset %+v", got)
	}
	// a removed profile falls back to the built-in default
	s.d.Prefs.Set(ctx, "defaultProfile.tv", "gone")
	if s.DefaultKey(ctx, domain.KindTV) != "hd1080p" {
		t.Fatal("missing key not skipped")
	}
}

func TestDefaultProfileFromConfigWins(t *testing.T) {
	ctx := context.Background()
	cfg := loadedConfig(t, managedProfileYAML+"mediaKinds:\n  tv:\n    defaultProfile: cfgp\n")
	s, _ := newService(t, newRepo(), cfg)
	s.d.Prefs = &memPrefs{m: map[string]string{"defaultProfile.tv": "hd720p"}}
	if s.DefaultKey(ctx, domain.KindTV) != "cfgp" {
		t.Fatal("config must win")
	}
	if d := s.Defaults(ctx); d.Managed == nil || d.TV != "cfgp" {
		t.Fatalf("%+v", d)
	}
	k := "hd720p"
	if _, err := s.SetDefaults(ctx, DefaultRequest{TV: &k}); !errors.Is(err, ErrDefaultLocked) {
		t.Fatalf("%v", err)
	}
	mux := http.NewServeMux()
	s.Mount(mounter{mux})
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("PUT", "/api/v1/preferences/default-profile", strings.NewReader(`{"tv":"hd720p"}`)))
	if w.Code != http.StatusForbidden {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/preferences/default-profile", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"tv":"cfgp"`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}
