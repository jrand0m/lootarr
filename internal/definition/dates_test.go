// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package definition

import (
	"testing"
	"time"
)

func TestParseDateFeedVariants(t *testing.T) {
	now := time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC)
	at := func(h, m, s int) time.Time { return time.Date(2021, 11, 15, h, m, s, 0, time.UTC) }
	for in, want := range map[string]time.Time{
		"Mon, 15 Nov 2021 10:00:00 +0000":        at(10, 0, 0),
		"Mon, 15 Nov 2021 10:00:00 +0200":        at(8, 0, 0),
		"Mon, 15 Nov 2021 10:00:00 -05:30":       at(15, 30, 0),
		"Mon, 15 Nov 2021 10:00:00 GMT":          at(10, 0, 0),
		"Mon, 15 Nov 2021 10:00:00 UT":           at(10, 0, 0),
		"Mon, 15 Nov 2021 10:00:00 Z":            at(10, 0, 0),
		"Mon, 15 Nov 2021 10:00:00 EST":          at(15, 0, 0),
		"Mon, 15 Nov 2021 10:00:00 EDT":          at(14, 0, 0),
		"Mon, 15 Nov 2021 10:00:00 CST":          at(16, 0, 0),
		"Mon, 15 Nov 2021 10:00:00 CDT":          at(15, 0, 0),
		"Mon, 15 Nov 2021 10:00:00 MST":          at(17, 0, 0),
		"Mon, 15 Nov 2021 10:00:00 MDT":          at(16, 0, 0),
		"Mon, 15 Nov 2021 10:00:00 PST":          at(18, 0, 0),
		"Mon, 15 Nov 2021 10:00:00 PDT":          at(17, 0, 0),
		"Mon, 15 Nov 2021 10:00:00 CET":          at(10, 0, 0),
		"Mon, 15 Nov 2021 10:00:00":              at(10, 0, 0),
		"15 Nov 2021 10:00:00 +0000":             at(10, 0, 0),
		"Monday, 15 Nov 2021 10:00 +0100":        at(9, 0, 0),
		"Mon,15 Nov 2021 10:00:00 +0000":         at(10, 0, 0),
		"Mon, 15 November 2021 10:00:00":         at(10, 0, 0),
		"Mon, 15 Nov 21 10:00 +0000":             at(10, 0, 0),
		"Mon, 15 Nov 2021 9:05:07 +0000":         at(9, 5, 7),
		"Mon, 15 Nov 2021 10:00:00 +0000 (UTC)":  at(10, 0, 0),
		"Mon, 5 Nov 2021 10:00:00 +0000":         time.Date(2021, 11, 5, 10, 0, 0, 0, time.UTC),
		"Mon, 15 Nov 1999 10:00:00 +0000":        time.Date(1999, 11, 15, 10, 0, 0, 0, time.UTC),
		"Mon, 15 Nov 99 10:00:00 +0000":          time.Date(1999, 11, 15, 10, 0, 0, 0, time.UTC),
		"Mon, 15 Nov 49 10:00:00 +0000":          time.Date(2049, 11, 15, 10, 0, 0, 0, time.UTC),
		"Mon, 15 Nov 50 10:00:00 +0000":          time.Date(1950, 11, 15, 10, 0, 0, 0, time.UTC),
		"Mon, 15 nov 2021 10:00:00 +0000":        at(10, 0, 0),
		"Mon, 15 Nov 2021 23:59:59 +2359":        time.Date(2021, 11, 15, 0, 0, 59, 0, time.UTC),
		"15 Nov 2021 10:00:00":                   at(10, 0, 0),
		"2021-11-15T10:00:00Z":                   at(10, 0, 0),
		"2021-11-15T10:00:00.5+01:00":            time.Date(2021, 11, 15, 9, 0, 0, 5e8, time.UTC),
		"2021-11-15T10:00:00+0100":               at(9, 0, 0),
		"2021-11-15 10:00:00 +01:00":             at(9, 0, 0),
		"1636970400":                             at(10, 0, 0),
		"Mon, 31 Feb 2021 10:00:00 +0000":        {},
		"Mon, 15 Nov 2021 25:00:00 +0000":        {},
		"Mon, 15 Nov 2021 10:61:00 +0000":        {},
		"Mon, 15 Nov 2021 10:00:61 +0000":        {},
		"Mon, 15 Foo 2021 10:00:00 +0000":        {},
		"Mon, 15 Nov 2021 10:00:00 +2500":        {},
		"Mon, 15 Nov 2021 10:00:00 +0099":        {},
		"Mon, 15 Nov 2021 10:00:00 garbage zone": {},
	} {
		if got := ParseDate(in, nil, now); !got.Equal(want) {
			t.Errorf("ParseDate(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestMailDateRefusesWhatItCannotRead(t *testing.T) {
	for _, in := range []string{
		"15 Foo 2021 10:00", "15 Nov 2021 10:00 garbage zone", "31 Feb 2021 10:00", "30 Feb 2021 10:00",
		"15 Nov 2021 24:00", "15 Nov 2021 10:60", "15 Nov 2021 10:00:60", "15 Nov 2021 10:00 +2400", "15 Nov 2021 10:00 +0060",
	} {
		if got, ok := mailDate(in); ok {
			t.Errorf("%q accepted as %v", in, got)
		}
	}
	if got, ok := mailDate("15 Nov 2021 10:00 +2359"); !ok || !got.Equal(time.Date(2021, 11, 14, 10, 1, 0, 0, time.UTC)) {
		t.Errorf("largest offset: %v %v", got, ok)
	}
	if got, ok := mailDate("15 Nov 2021 10:00 -0059"); !ok || !got.Equal(time.Date(2021, 11, 15, 10, 59, 0, 0, time.UTC)) {
		t.Errorf("largest minutes: %v %v", got, ok)
	}
}
