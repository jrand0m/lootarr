// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package calendar

import (
	"errors"
	"testing"
	"time"
)

func TestParseWindow(t *testing.T) {
	f, e, err := ParseWindow("", "", now)
	if err != nil || !f.Equal(time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)) || !e.Equal(f.AddDate(0, 0, 7)) {
		t.Fatalf("defaults: %v %v %v", f, e, err)
	}
	f, e, err = ParseWindow("2026-12-07", "2026-12-14T00:00:00Z", now)
	if err != nil || !f.Equal(from) || !e.Equal(to) {
		t.Fatalf("both forms: %v %v %v", f, e, err)
	}
	if f, e, err = ParseWindow("2026-12-07T05:00:00+02:00", "", now); err != nil || !f.Equal(time.Date(2026, 12, 7, 3, 0, 0, 0, time.UTC)) ||
		!e.Equal(f.AddDate(0, 0, 7)) || f.Location() != time.UTC {
		t.Fatalf("RFC 3339 in UTC, to defaults to a week later: %v %v %v", f, e, err)
	}
	if _, _, err = ParseWindow("2026-01-01", "2026-03-04", now); err != nil {
		t.Fatalf("62 days: %v", err)
	}
	for name, c := range map[string]struct{ from, to, field string }{
		"unparsable from": {"soon", "", "from"},
		"unparsable to":   {"2026-12-07", "later", "to"},
		"to before from":  {"2026-12-07", "2026-12-06", "to"},
		"empty window":    {"2026-12-07", "2026-12-07", "to"},
		"over 62 days":    {"2026-01-01T00:00:00Z", "2026-03-04T00:00:01Z", "to"},
	} {
		_, _, err := ParseWindow(c.from, c.to, now)
		var fe FieldError
		if !errors.As(err, &fe) || fe.Field != c.field || fe.Error() == "" {
			t.Errorf("%s: %v", name, err)
		}
	}
}
