// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package parse

import (
	"regexp"
	"strconv"
	"strings"
)

// trailingYear is a title followed by a year, bare or in parentheses.
var trailingYear = regexp.MustCompile(`^(.*\S)\s+(?:\((\d{4})\)|(\d{4}))$`)

// Years a trailing number is read as a year in.
const (
	firstYear = 1870
	lastYear  = 2100
)

// LookupTerm splits a metadata search term the way people type titles:
// "Night of the Living Dead 1968" or "… (1968)" is the title and the year.
// Without a trailing year the year is 0 and the title is the trimmed term.
func LookupTerm(term string) (string, int) {
	term = strings.TrimSpace(term)
	m := trailingYear.FindStringSubmatch(term)
	if m == nil {
		return term, 0
	}
	year, _ := strconv.Atoi(m[2] + m[3])
	if year < firstYear || year > lastYear {
		return term, 0
	}
	return m[1], year
}

// PreferYear moves the results from year to the front, keeping the order
// within each group.
func PreferYear[T any](recs []T, year int, yearOf func(T) int) []T {
	out := make([]T, 0, len(recs))
	var rest []T
	for _, r := range recs {
		if yearOf(r) == year {
			out = append(out, r)
		} else {
			rest = append(rest, r)
		}
	}
	return append(out, rest...)
}

// HasYear reports whether any result is from year.
func HasYear[T any](recs []T, year int, yearOf func(T) int) bool {
	for _, r := range recs {
		if yearOf(r) == year {
			return true
		}
	}
	return false
}
