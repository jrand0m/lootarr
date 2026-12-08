// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package parse

import "testing"

func TestLookupTermSplitsATrailingYear(t *testing.T) {
	cases := map[string]struct {
		title string
		year  int
	}{
		"Night of the Living Dead 1968":       {"Night of the Living Dead", 1968},
		"Night of the Living Dead (1968)":     {"Night of the Living Dead", 1968},
		"  Night of the Living Dead  (1968) ": {"Night of the Living Dead", 1968},
		"Blade Runner 2049":                   {"Blade Runner", 2049},
		"1917":                                {"1917", 0},
		"(1968)":                              {"(1968)", 0},
		"Title 1700":                          {"Title 1700", 0},
		"Title 2101":                          {"Title 2101", 0},
		"Title 1870":                          {"Title", 1870},
		"Title 2100":                          {"Title", 2100},
		"Title (19)":                          {"Title (19)", 0},
		"Title 12345":                         {"Title 12345", 0},
		"Title1968":                           {"Title1968", 0},
		"Title (1968":                         {"Title (1968", 0},
		"Title 1968)":                         {"Title 1968)", 0},
		"":                                    {"", 0},
	}
	for in, want := range cases {
		if title, year := LookupTerm(in); title != want.title || year != want.year {
			t.Errorf("%q: %q %d, want %q %d", in, title, year, want.title, want.year)
		}
	}
}

func TestPreferYearKeepsOrderWithinGroups(t *testing.T) {
	type rec struct {
		id   string
		year int
	}
	in := []rec{{"a", 1990}, {"b", 1968}, {"c", 2001}, {"d", 1968}}
	got := PreferYear(in, 1968, func(r rec) int { return r.year })
	want := "bdac"
	s := ""
	for _, r := range got {
		s += r.id
	}
	if s != want || len(got) != len(in) {
		t.Fatalf("%s, want %s", s, want)
	}
	if !HasYear(in, 2001, func(r rec) int { return r.year }) || HasYear(in, 1999, func(r rec) int { return r.year }) {
		t.Fatal("has year")
	}
}
