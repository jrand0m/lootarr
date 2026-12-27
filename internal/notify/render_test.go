// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package notify

import (
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
)

// placed marks every item of an import as linked where it lay.
func placed(ev domain.Event, placements ...string) domain.Event {
	d := ev.Data.(domain.ImportEventData)
	items := make([]domain.ImportItem, len(placements))
	for i, p := range placements {
		items[i] = d.Outcome.Items[0]
		items[i].Placement = p
	}
	d.Outcome.Items = items
	ev.Data = d
	return ev
}

func TestFilesAdoptedInPlaceSendNoNotification(t *testing.T) {
	adopted := placed(importEvent("a", "imported"), domain.PlacementInPlace, domain.PlacementInPlace)
	if g := Groups(adopted); len(g) != 0 {
		t.Fatalf("an adoption in place notifies nobody: %v", g)
	}
	if Wants([]string{"import", "upgrade"}, placed(importEvent("b", "upgraded"), domain.PlacementInPlace)) {
		t.Fatal("an adoption replacing a file notifies nobody")
	}
	mixed := placed(importEvent("c", "imported"), domain.PlacementInPlace, "")
	if g := Groups(mixed); len(g) != 1 || g[0] != "import" {
		t.Fatalf("an import with a downloaded file still notifies: %v", g)
	}
	if g := Groups(importEvent("d", "imported")); len(g) != 1 || g[0] != "import" {
		t.Fatalf("a download import notifies: %v", g)
	}
	none := importEvent("e", "imported")
	d := none.Data.(domain.ImportEventData)
	d.Outcome.Items = nil
	none.Data = d
	if g := Groups(none); len(g) != 1 {
		t.Fatalf("an import without items keeps its group: %v", g)
	}
}

func TestStorageIsToldOnceInWords(t *testing.T) {
	away := domain.Event{Type: domain.EvStorageAway, Data: domain.StorageEventData{Folders: []domain.AwayFolder{
		{Path: "/movies", Reason: "is missing"}, {Path: "/tv", Reason: "does not answer"}}}}
	title, body := Render(away)
	if title != "Storage is away: /movies, /tv" || body != "/movies is missing.\n/tv does not answer.\n"+
		"lootarr paused the downloads there and waits; everything goes on by itself once the storage is back." {
		t.Fatalf("%q %q", title, body)
	}
	if title, body := Render(domain.Event{Type: domain.EvStorageBack, Data: domain.StorageEventData{}}); title != "Storage is back" || body == "" {
		t.Fatalf("%q %q", title, body)
	}
	for _, ev := range []domain.Event{away, {Type: domain.EvStorageBack}} {
		if !Wants(nil, ev) || !Wants([]string{"health"}, ev) || Wants([]string{"grab"}, ev) {
			t.Errorf("%s: groups %v", ev.Type, Groups(ev))
		}
	}
	change := func(typ string) domain.Event {
		return domain.Event{Type: domain.EvHealthChanged, Data: map[string]any{"ref": domain.IntegrationRef{Type: typ}}}
	}
	if len(Groups(change(domain.StorageHealthType))) != 0 || len(Groups(change("indexer"))) != 1 {
		t.Error("the health change of storage would tell it twice")
	}
}
