// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package domain

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestChangeOriginDefaultsToUser(t *testing.T) {
	o, ok := ChangeOriginOf(context.Background())
	if ok || o.Actor != "user" || o.Origin != "user" || o.Node != "" {
		t.Fatalf("%+v %v", o, ok)
	}
}

func TestChangeOriginRoundTrip(t *testing.T) {
	want := ChangeOrigin{Actor: "peer", Origin: "peer", Node: "n1"}
	got, ok := ChangeOriginOf(WithChangeOrigin(context.Background(), want))
	if !ok || got != want {
		t.Fatalf("%+v %v", got, ok)
	}
}

func TestApplyOrigin(t *testing.T) {
	ctx := context.Background()
	a, d := ApplyOrigin(ctx, "system", ItemEventData{Origin: "list"})
	if a != "system" || d.Origin != "list" || d.Node != "" {
		t.Fatalf("no origin keeps the call's own: %s %+v", a, d)
	}
	a, d = ApplyOrigin(WithChangeOrigin(ctx, ChangeOrigin{Actor: "peer", Origin: "peer", Node: "n1"}), "user", ItemEventData{})
	if a != "peer" || d.Origin != "peer" || d.Node != "n1" {
		t.Fatalf("%s %+v", a, d)
	}
}

func TestItemEventCarriesTheOrigin(t *testing.T) {
	items := []EventItem{{Title: "x"}}
	ev := ItemEvent(context.Background(), EvItemUpdated, KindTV, "system", items, ItemEventData{Origin: "list"})
	if ev.Type != EvItemUpdated || ev.Kind != KindTV || ev.Actor != "system" || len(ev.Items) != 1 || ev.Data.(ItemEventData).Origin != "list" {
		t.Fatalf("no origin keeps the call's own: %+v", ev)
	}
	ctx := WithChangeOrigin(context.Background(), ChangeOrigin{Actor: "peer", Origin: "peer", Node: "n1"})
	ev = ItemEvent(ctx, EvItemAdded, KindMusic, "user", nil, ItemEventData{})
	if d := ev.Data.(ItemEventData); ev.Actor != "peer" || d.Origin != "peer" || d.Node != "n1" {
		t.Fatalf("%+v", ev)
	}
}

func TestItemEventDataNodeJSON(t *testing.T) {
	b, _ := json.Marshal(ItemEventData{Node: "n1"})
	if !strings.Contains(string(b), `"node":"n1"`) {
		t.Fatal(string(b))
	}
	b, _ = json.Marshal(ItemEventData{})
	if strings.Contains(string(b), "node") {
		t.Fatal(string(b))
	}
}

func TestProtoPeer(t *testing.T) {
	if ProtoPeer != "peer" {
		t.Fatal(ProtoPeer)
	}
}

func TestFederationEventsAreCatalogued(t *testing.T) {
	for _, ev := range []EventType{EvFederationHint, EvFederationApplied} {
		if !ev.Known() || !ev.Persisted() || !ev.Streamed() {
			t.Errorf("%s: known=%v history=%v stream=%v", ev, ev.Known(), ev.Persisted(), ev.Streamed())
		}
	}
	if EvFederationHint != "federation.hint" || EvFederationApplied != "federation.applied" {
		t.Fatal("event names")
	}
}

func TestFederationPayloadsJSON(t *testing.T) {
	b, _ := json.Marshal(FederationHintData{ItemKey: "k", Outcome: "used", Peer: "p"})
	if string(b) != `{"itemKey":"k","outcome":"used","peer":"p"}` {
		t.Fatal(string(b))
	}
	b, _ = json.Marshal(FederationAppliedData{ItemKey: "k", OriginNode: "n", OriginName: "N", Ops: []string{"add"}})
	if string(b) != `{"itemKey":"k","originNode":"n","originName":"N","ops":["add"]}` {
		t.Fatal(string(b))
	}
}
