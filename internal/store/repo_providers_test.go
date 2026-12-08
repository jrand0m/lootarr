// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

func TestProvidersRepo(t *testing.T) {
	ctx := context.Background()
	s := open(t, t.TempDir())
	r := s.Providers()
	if _, ok, err := r.Get(ctx, "x"); ok || err != nil {
		t.Fatalf("empty get %v %v", ok, err)
	}
	t0 := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	row := ProviderRow{ModuleID: "directplayprofiles", Settings: []byte(`{"g1Devices":["ps5"]}`)}
	if err := r.Save(ctx, row, t0); err != nil {
		t.Fatal(err)
	}
	got, ok, err := r.Get(ctx, "directplayprofiles")
	if !ok || err != nil || got.ApplyUpdates != "ask" || got.Detached != nil && len(got.Detached) != 0 || !got.AppliedAt.IsZero() || got.Pending != nil || !got.UpdatedAt.Equal(t0) {
		t.Fatalf("defaults %+v %v", got, err)
	}
	full := ProviderRow{ModuleID: "directplayprofiles", Settings: []byte(`{"a":1}`), ApplyUpdates: "auto", AppliedHash: "h",
		AppliedModuleVersion: "1.0.0", AppliedDataVersion: "2026.12.0", AppliedHostHash: "hh", AppliedAt: t0, Pending: []byte(`{"planId":"p"}`),
		Detached: []string{"g1playson"}, Orphaned: map[string]string{"g1medium": "directplayprofilxg1medium"},
		Adopted: map[string]string{"g1nosound": "audiops5"}, Error: "boom"}
	if err := r.Save(ctx, full, t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	got, _, _ = r.Get(ctx, "directplayprofiles")
	full.UpdatedAt = t0.Add(time.Minute)
	if !reflect.DeepEqual(got, full) {
		t.Fatalf("round trip\n got %+v\nwant %+v", got, full)
	}
	_ = r.Save(ctx, ProviderRow{ModuleID: "another"}, t0)
	if list, err := r.List(ctx); err != nil || len(list) != 2 || list[0].ModuleID != "another" {
		t.Fatalf("list %+v %v", list, err)
	}
}

func TestQualityOriginsBatchAndReassign(t *testing.T) {
	ctx := context.Background()
	s := open(t, t.TempDir())
	q := s.Quality()
	now := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	managed := QualityObject{Key: "pxa", Name: "A", Doc: []byte(`{}`), Origin: QualityOrigin{Module: "p", LocalKey: "a", Hash: "h1"}}
	err := q.Batch(ctx, []QualityOp{
		{Table: TableFormats, Save: true, Object: managed},
		{Table: TableFormats, Save: true, Object: QualityObject{Key: "mine", Name: "Mine", Doc: []byte(`{}`)}},
		{Table: TableProfiles, Save: true, Object: QualityObject{Key: "pxp", Name: "P", Doc: []byte(`{}`), Origin: QualityOrigin{Module: "p", LocalKey: "p", Hash: "h2"}}},
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	list, _ := q.List(ctx, TableFormats)
	if len(list) != 2 || list[1].Origin != managed.Origin || list[0].Origin.Managed() {
		t.Fatalf("origins %+v", list)
	}
	// detach in place: same key, origin cleared
	managed.Origin = QualityOrigin{}
	if err := q.Batch(ctx, []QualityOp{{Table: TableFormats, Save: true, Object: managed}, {Table: TableProfiles, Key: "pxp"}}, now); err != nil {
		t.Fatal(err)
	}
	list, _ = q.List(ctx, TableFormats)
	if list[1].Origin.Managed() {
		t.Fatal("detach kept the origin")
	}
	if p, _ := q.List(ctx, TableProfiles); len(p) != 0 {
		t.Fatal("batch delete")
	}
	if _, _, err := s.Movies().Add(ctx, domain.Movie{TMDBID: 1, Title: "M", ProfileKey: "old", MinAvailability: domain.AvailReleased}); err != nil {
		t.Fatal(err)
	}
	if n, err := q.ReassignProfile(ctx, "old", "new"); n != 1 || err != nil {
		t.Fatalf("reassign %d %v", n, err)
	}
	if n, _ := q.ProfileUse(ctx, "new"); n != 1 {
		t.Fatal("moved item not counted")
	}
	// a failing op rolls the whole batch back
	bad := []QualityOp{{Table: TableFormats, Save: true, Object: QualityObject{Key: "x", Name: "X", Doc: []byte(`{}`)}}, {Table: "nope", Key: "y"}}
	if err := q.Batch(ctx, bad, now); err == nil {
		t.Fatal("bad table accepted")
	}
	if list, _ := q.List(ctx, TableFormats); len(list) != 2 {
		t.Fatal("batch not atomic")
	}
}

func TestProvidersRepoRawColumns(t *testing.T) {
	ctx := context.Background()
	s := open(t, t.TempDir())
	if err := s.Providers().Save(ctx, ProviderRow{ModuleID: "m", Pending: []byte("1")}, time.Now()); err != nil {
		t.Fatal(err)
	}
	var detached, orphaned string
	var pending *string
	if err := s.R().QueryRow("SELECT detached, orphaned, pending FROM profile_providers WHERE module_id = 'm'").Scan(&detached, &orphaned, &pending); err != nil {
		t.Fatal(err)
	}
	if detached != "[]" || orphaned != "{}" || pending == nil || *pending != "1" {
		t.Fatalf("%q %q %v", detached, orphaned, pending)
	}
}
