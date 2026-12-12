// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package config

import (
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/naming"
)

func TestNamingDefaultsToTheBuiltInTemplates(t *testing.T) {
	c := mustLoad(t, inputs(nil, nil, nil))
	for k, want := range map[domain.MediaKind]naming.Scheme{domain.KindTV: naming.DefaultTV(), domain.KindMovie: naming.DefaultMovie(),
		domain.KindMusic: naming.DefaultMusic(), domain.KindBook: naming.DefaultBook()} {
		if got := c.NamingFor(k); got != want {
			t.Errorf("%s: %+v, want %+v", k, got, want)
		}
	}
	if (*Config)(nil).NamingFor(domain.KindMovie) != naming.DefaultMovie() {
		t.Fatal("nil config must name like the built-in templates")
	}
	if got := c.NamingFor("comics"); got != (naming.Scheme{Rename: true, Colon: naming.ColonSmart}) {
		t.Fatalf("kind without templates %+v", got)
	}
	file := "naming:\n  book:\n    rename: false\n    bookFile: '{Book Title}{ - Part}'\n"
	b := mustLoad(t, inputs([]string{"--configFile=/c.yml"}, nil, map[string]string{"/c.yml": file})).NamingFor(domain.KindBook)
	if b.Rename || b.File != "{Book Title}{ - Part}" || b.Folder != naming.DefaultAuthorFolder || b.Sub != naming.DefaultBookFolder {
		t.Fatalf("book naming %+v", b)
	}
}

func TestNamingSectionIsReadAndValidated(t *testing.T) {
	file := "naming:\n  movie:\n    rename: false\n    colon: dash\n    movieFile: '{Movie Title} [{Quality Full}]'\n"
	c := mustLoad(t, inputs([]string{"--configFile=/c.yml"}, nil, map[string]string{"/c.yml": file}))
	m := c.NamingFor(domain.KindMovie)
	if m.Rename || m.Colon != naming.ColonDash || m.File != "{Movie Title} [{Quality Full}]" || m.Folder != naming.DefaultMovieFolder {
		t.Fatalf("%+v", m)
	}
	if c.ManagedBy("naming.movie.movieFile") == nil || c.ManagedBy("naming.tv.episodeFile") != nil {
		t.Fatal("managed markers")
	}
	bad := "naming:\n  tv:\n    episodeFile: '{Nope}'\n"
	_, err := Load(inputs([]string{"--configFile=/c.yml"}, nil, map[string]string{"/c.yml": bad}), testRegistry(t))
	if err == nil || !strings.Contains(err.Error(), "unknown token") {
		t.Fatalf("want template error, got %v", err)
	}
}

func TestNamingTemplatesListEachKindsTemplateFields(t *testing.T) {
	got := NamingTemplates(domain.KindMovie)
	if len(got) != 2 || got[0].Field != "movieFolder" || got[1].Field != "movieFile" || got[0].Doc == "" {
		t.Fatal(got)
	}
	book := NamingTemplates(domain.KindBook)
	if len(NamingTemplates(domain.KindTV)) != 3 || len(book) != 3 || book[0].Field != "authorFolder" || book[2].Field != "bookFile" {
		t.Fatal("tv or book", book)
	}
}
