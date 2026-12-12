// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package config

import (
	"testing"
	"time"
)

func TestLeavesOfTheAutomationSection(t *testing.T) {
	c := mustLoad(t, inputs([]string{"--configFile=/c.yml"}, nil,
		map[string]string{"/c.yml": "automation:\n  rules:\n    recyclepurge: { mode: live }\n  rotation:\n    band: 4\n"}))
	leaves, ok := c.Leaves("automation")
	if !ok {
		t.Fatal("automation is a section")
	}
	byKey := map[string]Leaf{}
	for _, l := range leaves {
		byKey[l.Key] = l
	}
	band := byKey["automation.rotation.band"]
	if band.Value != "4" || band.Managed == nil || band.Managed.Kind != SourceFile || band.Managed.File != "/c.yml" || band.Doc == "" {
		t.Fatalf("band %+v", band)
	}
	env := mustLoad(t, inputs(nil, []string{"LOOTARR_AUTOMATION_PRIORITY_MAX=5"}, nil))
	if p, _ := env.Leaves("automation"); p[len(p)-1].Value != "5" || p[len(p)-1].Managed == nil || p[len(p)-1].Managed.Kind != SourceEnv {
		t.Fatalf("priority %+v", p[len(p)-1])
	}
	if q := byKey["automation.niceIndexing.quietFor"]; q.Value != "30s" || q.Managed != nil {
		t.Fatalf("defaulted %+v", q)
	}
	for key := range byKey {
		if len(key) > len("automation.rules") && key[:len("automation.rules")] == "automation.rules" {
			t.Errorf("rule modes belong to the rule list: %s", key)
		}
	}
	if leaves[0].Key != "automation.rotation.mode" {
		t.Fatalf("schema order: %s", leaves[0].Key)
	}
	if _, ok := c.Leaves("nope"); ok {
		t.Fatal("unknown section")
	}
	if _, ok := c.Leaves("legacy"); !ok {
		t.Fatal("every object section has leaves")
	}
}

func TestLeavesSkipSecretsAndFormatValues(t *testing.T) {
	node := obj("", Field{Name: "token", Node: &Node{Kind: KindSecret}}, Field{Name: "wait", Node: &Node{Kind: KindDuration}},
		Field{Name: "hosts", Node: &Node{Kind: KindList, Elem: &Node{Kind: KindString}}},
		Field{Name: "unset", Node: &Node{Kind: KindString, Doc: "d"}},
		Field{Name: "peers", Node: &Node{Kind: KindMap, Elem: obj("")}},
		Field{Name: "list", Node: &Node{Kind: KindList, Elem: obj("")}})
	got := leavesOf(node, tree{"token": NewSecret("s"), "wait": 90 * time.Second, "hosts": []any{"a", "b"}}, "x",
		func(key string) *Managed { return &Managed{Key: key, Kind: SourceArgs} })
	if len(got) != 3 || got[0].Key != "x.wait" || got[0].Value != "1m30s" || got[1].Value != "a, b" || got[2].Value != "" ||
		got[2].Doc != "d" || got[2].Managed.Key != "x.unset" {
		t.Fatalf("%+v", got)
	}
}
