// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package domain

import (
	"encoding/json"
	"testing"
)

func TestLibraryEventsAreInHistoryAndStreamed(t *testing.T) {
	want := map[EventType]string{EvFileRestored: "file.restored", EvLibraryScanned: "library.scanned",
		EvUnmappedAdopted: "unmapped.adopted", EvUnmappedIgnored: "unmapped.ignored"}
	for ev, name := range want {
		if string(ev) != name || !ev.Known() || !ev.Persisted() || !ev.Streamed() {
			t.Errorf("%s: name=%s known=%v history=%v stream=%v", name, ev, ev.Known(), ev.Persisted(), ev.Streamed())
		}
	}
}

func jsonOf(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestScanReportJSON(t *testing.T) {
	r := ScanReport{Roots: []ScanRoot{{Path: "/m", Kind: KindMovie, Available: true, Files: 3, Unmapped: 2, Added: 1, Removed: 1}},
		Unmapped: 2, Added: 1, Removed: 1, Ignored: 1, Unavailable: 0, TookMS: 12, Reason: "periodic"}
	want := `{"roots":[{"path":"/m","kind":"movie","available":true,"files":3,"unmapped":2,"added":1,"removed":1}],` +
		`"unmapped":2,"added":1,"removed":1,"ignored":1,"unavailable":0,"tookMs":12,"reason":"periodic"}`
	if got := jsonOf(t, r); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestUnmappedEventDataJSON(t *testing.T) {
	if got := jsonOf(t, UnmappedEventData{Path: "/m/a.mkv", Root: "/m", Confidence: "high"}); got !=
		`{"path":"/m/a.mkv","root":"/m","confidence":"high"}` {
		t.Errorf("adopted: %s", got)
	}
	ign := true
	got := jsonOf(t, UnmappedEventData{Path: "/m/a.mkv", Root: "/m", ReplacedPath: "/m/b.mkv", Ignored: &ign})
	if got != `{"path":"/m/a.mkv","root":"/m","replacedPath":"/m/b.mkv","ignored":true}` {
		t.Errorf("full: %s", got)
	}
	no := false
	if got := jsonOf(t, UnmappedEventData{Path: "/p", Root: "/r", Ignored: &no}); got != `{"path":"/p","root":"/r","ignored":false}` {
		t.Errorf("stop ignoring: %s", got)
	}
}

func TestImportItemPlacement(t *testing.T) {
	if got := jsonOf(t, ImportItem{Item: ItemRef{Kind: KindMovie, ID: 1}, Outcome: "imported"}); got !=
		`{"item":{"kind":"movie","id":1},"outcome":"imported"}` {
		t.Errorf("download import: %s", got)
	}
	got := jsonOf(t, ImportItem{Item: ItemRef{Kind: KindMovie, ID: 1}, Outcome: "imported", Placement: PlacementInPlace})
	if got != `{"item":{"kind":"movie","id":1},"outcome":"imported","placement":"in-place"}` {
		t.Errorf("adoption: %s", got)
	}
}
