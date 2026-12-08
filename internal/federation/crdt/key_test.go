// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package crdt

import (
	"encoding/json"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
)

const artistMBID = "a74b1b7f-71a5-4011-9441-d0b5e4122711"

func TestParseItemKeyAcceptsEachKindsForm(t *testing.T) {
	cases := map[string]struct {
		kind   domain.MediaKind
		scheme string
		id     string
	}{
		"movie:tmdb:603":         {domain.KindMovie, "tmdb", "603"},
		"tv:tmdb:1399":           {domain.KindTV, "tmdb", "1399"},
		"music:mb:" + artistMBID: {domain.KindMusic, "mb", artistMBID},
		"movie:tmdb:9999999999":  {domain.KindMovie, "tmdb", "9999999999"},
	}
	for s, want := range cases {
		k, err := ParseItemKey(s)
		if err != nil {
			t.Errorf("ParseItemKey(%q): %v", s, err)
			continue
		}
		if k.Kind() != want.kind || k.Scheme() != want.scheme || k.ID() != want.id || k.String() != s {
			t.Errorf("ParseItemKey(%q) = %v/%v/%v %q", s, k.Kind(), k.Scheme(), k.ID(), k.String())
		}
	}
}

func TestParseItemKeyRejectsOtherForms(t *testing.T) {
	for _, s := range []string{
		"",
		"movie:tmdb:",
		"movie:tmdb:0",
		"movie:tmdb:0603",
		"movie:tmdb:-1",
		"movie:tmdb:12345678901",
		"movie:tvdb:603",
		"movie:imdb:tt1234567",
		"tv:tvdb:1399",
		"tv:tmdb:abc",
		"music:mb:" + "A74B1B7F-71A5-4011-9441-D0B5E4122711",
		"music:mb:not-a-uuid",
		"music:tmdb:603",
		"book:gr:1",
		"Movie:tmdb:603",
		"movie:tmdb:603:extra",
		" movie:tmdb:603",
	} {
		if k, err := ParseItemKey(s); err == nil {
			t.Errorf("ParseItemKey(%q) = %v, want an error", s, k)
		}
	}
}

func TestKeyForPicksTheKindsScheme(t *testing.T) {
	k, err := KeyFor(domain.KindTV, "1399")
	if err != nil || k.String() != "tv:tmdb:1399" {
		t.Fatalf("KeyFor(tv) = %v, %v", k, err)
	}
	k, err = KeyFor(domain.KindMusic, artistMBID)
	if err != nil || k.String() != "music:mb:"+artistMBID {
		t.Fatalf("KeyFor(music) = %v, %v", k, err)
	}
	if _, err := KeyFor(domain.KindBook, "1"); err == nil {
		t.Fatal("KeyFor(book) accepted a kind that is not replicated")
	}
	if _, err := KeyFor(domain.KindMovie, "x"); err == nil {
		t.Fatal("KeyFor(movie, x) accepted a bad id")
	}
}

func TestItemKeyZeroAndJSON(t *testing.T) {
	var zero ItemKey
	if !zero.IsZero() {
		t.Fatal("zero key not zero")
	}
	k := mustKey(t, "movie:tmdb:603")
	if k.IsZero() {
		t.Fatal("parsed key is zero")
	}
	b, err := json.Marshal(map[string]ItemKey{"k": k})
	if err != nil || string(b) != `{"k":"movie:tmdb:603"}` {
		t.Fatalf("Marshal = %s, %v", b, err)
	}
	var back map[string]ItemKey
	if err := json.Unmarshal(b, &back); err != nil || back["k"] != k {
		t.Fatalf("Unmarshal = %v, %v", back, err)
	}
	if err := json.Unmarshal([]byte(`{"k":"movie:tmdb:x"}`), &back); err == nil {
		t.Fatal("Unmarshal accepted a bad key")
	}
}

func mustKey(t testing.TB, s string) ItemKey {
	t.Helper()
	k, err := ParseItemKey(s)
	if err != nil {
		t.Fatal(err)
	}
	return k
}
