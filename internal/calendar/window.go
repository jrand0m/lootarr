// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package calendar

import "time"

// MaxWindow is the longest window one calendar read covers.
const MaxWindow = 62 * 24 * time.Hour

// FieldError names the query field a window was refused for.
type FieldError struct {
	Field, Message string
}

func (e FieldError) Error() string { return e.Field + " " + e.Message }

// ParseWindow reads [from, to) from RFC 3339 times or YYYY-MM-DD dates
// (midnight UTC); from defaults to today at midnight UTC and to to a week
// later. The window must be non-empty and at most MaxWindow long (pure).
func ParseWindow(fromArg, toArg string, now time.Time) (time.Time, time.Time, error) {
	from, err := parseTime(fromArg, "from", now.UTC().Truncate(24*time.Hour))
	if err != nil {
		return from, from, err
	}
	to, err := parseTime(toArg, "to", from.AddDate(0, 0, 7))
	switch {
	case err != nil:
	case !to.After(from):
		err = FieldError{"to", "must be after from"}
	case to.Sub(from) > MaxWindow:
		err = FieldError{"to", "must be at most 62 days after from"}
	}
	return from, to, err
}

func parseTime(v, field string, def time.Time) (time.Time, error) {
	if v == "" {
		return def, nil
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t.UTC(), nil
	}
	if t, err := time.Parse(time.DateOnly, v); err == nil {
		return t, nil
	}
	return def, FieldError{field, "must be a date (YYYY-MM-DD) or an RFC 3339 time"}
}
