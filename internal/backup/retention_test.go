// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package backup

import (
	"slices"
	"testing"
)

func archive(kind Kind, day int) Archive {
	t := at.AddDate(0, 0, day)
	return Archive{Name: Format(kind, t), Kind: kind, CreatedAt: t}
}

func names(list []Archive) []string {
	var out []string
	for _, a := range list {
		out = append(out, a.Name)
	}
	return out
}

func TestRemoveKeepsTheNewestScheduledOnly(t *testing.T) {
	list := []Archive{archive(Scheduled, 3), archive(Manual, -10), archive(Scheduled, 1), archive(PreRestore, -9),
		archive(Scheduled, 5), archive(PreMigration, -8), archive(Scheduled, 2), archive(Scheduled, 4)}
	got := names(Remove(list, 3))
	want := names([]Archive{archive(Scheduled, 1), archive(Scheduled, 2)})
	if !slices.Equal(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	if r := Remove(list, 5); r != nil {
		t.Fatalf("five scheduled with keep 5: %v", names(r))
	}
	if r := Remove(list, 4); len(r) != 1 || r[0].Name != archive(Scheduled, 1).Name {
		t.Fatalf("keep 4: %v", names(r))
	}
	if r := Remove([]Archive{archive(Manual, 1), archive(Manual, 2)}, 1); r != nil {
		t.Fatalf("manual removed: %v", names(r))
	}
}

func TestNewestFirstOrdersBySecondThenSuffix(t *testing.T) {
	a, b := archive(Manual, 0), archive(Manual, 0)
	b.Name = "lootarr-20261208T031500Z-manual-2.tar.gz"
	c := b
	c.Name = "lootarr-20261208T031500Z-manual-3.tar.gz"
	old := archive(Scheduled, -1)
	newer := archive(Scheduled, 1)
	list := []Archive{old, a, c, newer, b}
	NewestFirst(list)
	want := []string{newer.Name, c.Name, b.Name, a.Name, old.Name}
	if got := names(list); !slices.Equal(got, want) {
		t.Fatalf("got %v", got)
	}
}
