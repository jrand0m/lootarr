// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package scrape

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseScrape(t *testing.T) {
	a, b := strings.Repeat("a", 20), strings.Repeat("b", 20)
	for _, tc := range []struct {
		body string
		want map[hash]Count
	}{
		{"de", map[hash]Count{}},
		{"d5:filesi1ee", map[hash]Count{}},
		{"d5:filesd20:" + a + "d8:completei3e10:incompletei4eeee", map[hash]Count{hash([]byte(a)): {3, 4}}},
		{"d5:filesd20:" + a + "i5e20:" + b + "de3:abcdeee", map[hash]Count{hash([]byte(b)): {}}},
		{"d5:filesd20:" + a + "d8:complete1:x10:incompletei-2eeee", map[hash]Count{hash([]byte(a)): {0, 0}}}, // a non-number and a negative count read as 0
	} {
		got, err := parseScrape([]byte(tc.body))
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("parseScrape(%q) = %v, %v; want %v", tc.body, got, err, tc.want)
		}
	}
}

func TestParseScrapeFailures(t *testing.T) {
	for _, body := range []string{"", "le", "i1e", "d14:failure reason4:nopee", "d14:failure reason0:e"} {
		if got, err := parseScrape([]byte(body)); err == nil {
			t.Errorf("parseScrape(%q) = %v, want an error", body, got)
		}
	}
}
