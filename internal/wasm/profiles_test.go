// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package wasm

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/wasm/wasmtest"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

func TestProfilesKindAdapter(t *testing.T) {
	e := engine(t)
	m := load(t, e, wasmtest.Module(t, "./internal/wasm/testdata/profiles"), nil)
	if m.Kind() != abi.KindProfiles {
		t.Fatalf("kind %s", m.Kind())
	}
	spec, ok := Spec(abi.KindProfiles)
	if !ok || spec.Kind != plugin.KindProfiles || len(spec.Events) != 0 {
		t.Fatalf("spec %+v", spec)
	}
	p, err := m.NewPool(Binding{Key: "p"})
	if err != nil {
		t.Fatal(err)
	}
	prov, ok := spec.Adapter(NewHandle(p)).(plugin.ProfileProvider)
	if !ok {
		t.Fatal("adapter is not a ProfileProvider")
	}
	defer prov.(*Profiles).Close()
	if prov.(Handled).ModuleHandle() == nil {
		t.Error("handle")
	}
	d, err := prov.Describe(context.Background())
	if err != nil || d.DataVersion != "t1" || d.Onboarding.Steps[0].Fields[0] != "name" {
		t.Fatalf("describe %+v %v", d, err)
	}
	raw, err := prov.Generate(context.Background(), abi.GenerateRequest{Settings: map[string]any{"name": "TV"},
		Host: abi.HostModel{Conditions: map[string][]string{"codec": {"h265", "h264"}}}})
	if err != nil {
		t.Fatal(err)
	}
	var decl abi.Declaration
	if err := json.Unmarshal(raw, &decl); err != nil || decl.Formats[0].Name != "Plays on TV" || decl.Formats[0].Conditions[0].Values[0] != "h265" {
		t.Fatalf("generate %s %v", raw, err)
	}
	if _, err := prov.Generate(context.Background(), abi.GenerateRequest{Settings: map[string]any{"name": "fail"}}); err == nil {
		t.Error("a module error must be returned")
	}
}

func TestProfilesKindIsListed(t *testing.T) {
	names := KindNames()
	if len(names) != 3 || names[0] != abi.KindChatbot || names[1] != abi.KindDownloader || names[2] != abi.KindProfiles {
		t.Fatalf("%v", names)
	}
}
