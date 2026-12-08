// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"context"
	"testing"
)

func TestRateLimitsRoundTripAndSurviveReopen(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	s := open(t, dir)
	r := s.RateLimits()
	if err := r.SaveRateLimit(ctx, "api.example.org", []byte(`{"a":1}`)); err != nil {
		t.Fatal(err)
	}
	if err := r.SaveRateLimit(ctx, "api.example.org", []byte(`{"a":2}`)); err != nil {
		t.Fatal(err)
	}
	s.Close()
	got, err := open(t, dir).RateLimits().LoadRateLimits(ctx)
	if err != nil || len(got) != 1 || string(got["api.example.org"]) != `{"a":2}` {
		t.Fatalf("%v %q", err, got)
	}
}
