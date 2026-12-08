// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package definition

import (
	"regexp"
	"strconv"
	"time"
)

// mailPattern is an RFC 822 date as feeds write it, read leniently: the
// weekday may be missing or spelled out, the day may have one digit, the
// month may be spelled out, the year may have two digits, and the seconds,
// the zone and a trailing "(comment)" may be missing.
var mailPattern = regexp.MustCompile(`^(?:[A-Za-z]+,?\s*)?(\d{1,2})\s+([A-Za-z]{3})[A-Za-z]*\.?\s+(\d{4}|\d{2})\s+` +
	`(\d{1,2}):(\d{2})(?::(\d{2}))?\s*(.*?)\s*(?:\([^)]*\))?$`)

// mailDate reads an RFC 822 date; ok is false when s is not one or names a
// day or time that does not exist.
func mailDate(s string) (time.Time, bool) {
	m := mailPattern.FindStringSubmatch(s)
	if m == nil {
		return time.Time{}, false
	}
	month, err := time.Parse("Jan", m[2])
	zone, zoneOK := mailZone(m[7])
	if err != nil || !zoneOK {
		return time.Time{}, false
	}
	day, h, mi, sec := atoi(m[1]), atoi(m[4]), atoi(m[5]), atoi(m[6])
	t := time.Date(mailYear(m[3]), month.Month(), day, h, mi, sec, 0, zone)
	// time.Date carries an out-of-range field into the next one, so a date
	// that does not exist comes back with different fields.
	if [4]int{t.Day(), t.Hour(), t.Minute(), t.Second()} != [4]int{day, h, mi, sec} {
		return time.Time{}, false
	}
	return t.UTC(), true
}

// mailYear reads a year; two digits are 2000–2049 or 1950–1999 (RFC 5322).
func mailYear(s string) int {
	y := atoi(s)
	switch {
	case len(s) == 4:
		return y
	case y < 50:
		return 2000 + y
	}
	return 1900 + y
}

// namedZones are the zones RFC 822 names, as hours east of UTC.
var namedZones = map[string]int{"UT": 0, "UTC": 0, "GMT": 0, "Z": 0,
	"EST": -5, "EDT": -4, "CST": -6, "CDT": -5, "MST": -7, "MDT": -6, "PST": -8, "PDT": -7}

var (
	offsetPattern = regexp.MustCompile(`^([+-])(\d{2}):?(\d{2})$`)
	abbreviation  = regexp.MustCompile(`^[A-Za-z]{1,5}$`)
)

// mailZone reads a zone: an offset, a zone RFC 822 names, or nothing or
// another abbreviation, which is taken as UTC because abbreviations are
// ambiguous.
func mailZone(z string) (*time.Location, bool) {
	if h, ok := namedZones[z]; ok {
		return time.FixedZone(z, h*3600), true
	}
	if m := offsetPattern.FindStringSubmatch(z); m != nil {
		return offsetZone(m[1], atoi(m[2]), atoi(m[3]))
	}
	return time.UTC, z == "" || abbreviation.MatchString(z)
}

func offsetZone(sign string, h, m int) (*time.Location, bool) {
	secs := h*3600 + m*60
	if sign == "-" {
		secs = -secs
	}
	return time.FixedZone("", secs), h < 24 && m < 60
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}
