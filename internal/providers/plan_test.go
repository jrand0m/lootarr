// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package providers

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/profiles"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// applied turns a plan's upserts into the objects the profile service would
// then hold.
func applied(p Plan, before []profiles.ObjectInfo) []profiles.ObjectInfo {
	out := map[string]profiles.ObjectInfo{}
	var order []string
	for _, o := range before {
		out[objKey(o.Type, o.Key)] = o
		order = append(order, objKey(o.Type, o.Key))
	}
	for _, op := range p.Ops() {
		k := objKey(op.Type, op.Key)
		if op.Action != profiles.ActUpsert {
			delete(out, k)
			continue
		}
		var doc any = op.Format
		name := ""
		if op.Profile != nil {
			doc, name = op.Profile, op.Profile.Name
		} else {
			name = op.Format.Name
		}
		raw, _ := json.Marshal(doc)
		if _, ok := out[k]; !ok {
			order = append(order, k)
		}
		out[k] = profiles.ObjectInfo{Type: op.Type, Key: op.Key, Name: name, Origin: "plugin", Module: mod, Local: op.LocalKey, Hash: op.Hash, Doc: raw}
	}
	var list []profiles.ObjectInfo
	for _, k := range order {
		if o, ok := out[k]; ok {
			list = append(list, o)
		}
	}
	return list
}

func actions(p Plan) map[string]string {
	out := map[string]string{}
	for _, e := range p.Entries {
		out[e.LocalKey] = e.Action
	}
	return out
}

func TestDiffCreateThenUnchanged(t *testing.T) {
	v := mustParse(t, goodDecl())
	p := Diff(nil, v, State{})
	if p.Count(ActCreate) != 4 || p.Empty() || len(p.Ops()) != 4 || len(p.ID) != 64 {
		t.Fatalf("%+v", p)
	}
	objs := applied(p, nil)
	again := Diff(objs, v, State{})
	if !again.Empty() || again.Count(ActUnchanged) != 4 || len(again.Ops()) != 0 {
		t.Fatalf("second diff %+v", again)
	}
	if again.ID == p.ID {
		t.Error("the plan id must change with the state")
	}
	if Diff(objs, v, State{}).ID != again.ID {
		t.Error("plan id not stable")
	}
}

func TestDiffUpdateRetireAndKeep(t *testing.T) {
	v := mustParse(t, goodDecl())
	objs := applied(Diff(nil, v, State{}), nil)
	d := goodDecl()
	d.Profiles[0].Sizes[0].Max = 70
	d.Formats = d.Formats[:2]
	d.Profiles[0].Scores = d.Profiles[0].Scores[:2]
	d.Profiles = append(d.Profiles, abi.ProfileDecl{Key: "g1high", Name: "High · My devices", Kinds: []string{"movie"},
		Groups: []abi.GroupDecl{{Qualities: []string{"webdl-2160p"}}}, Cutoff: "webdl-2160p"})
	p := Diff(objs, mustParse(t, d), State{})
	got := actions(p)
	if got["g1medium"] != ActUpdate || got["g1hi10"] != ActRetire || got["g1high"] != ActCreate || got["g1playson"] != ActUnchanged {
		t.Fatalf("%v", got)
	}
	var upd Entry
	for _, e := range p.Entries {
		if e.LocalKey == "g1medium" {
			upd = e
		}
	}
	if len(upd.Changes) != 4 || upd.Changes[3].Path != "sizes.0.max" || upd.Changes[3].After != 70.0 || upd.Changes[0].Path != "formats.2.format" {
		t.Fatalf("changes %+v", upd.Changes)
	}
	// a retired object in use is kept for the owner
	for i := range objs {
		if objs[i].Key == StoredKey(mod, "g1hi10") {
			objs[i].UsedBy = 1
		}
	}
	if a := actions(Diff(objs, mustParse(t, d), State{}))["g1hi10"]; a != ActRetireKeep {
		t.Fatalf("in use: %s", a)
	}
}

func TestDiffSkipsWhatTheOwnerOwns(t *testing.T) {
	v := mustParse(t, goodDecl())
	objs := applied(Diff(nil, v, State{}), nil)
	// detached: listed and skipped, even when the content changes
	d := goodDecl()
	d.Formats[0].Name = "Plays on everything"
	p := Diff(objs, mustParse(t, d), State{Detached: []string{"g1playson"}})
	if actions(p)["g1playson"] != ActDetached || len(p.Ops()) != 0 {
		t.Fatalf("%+v", p)
	}
	// an owner-owned object with the stored key (left after uninstall) is skipped
	for i := range objs {
		if objs[i].Type == profiles.TypeProfile {
			objs[i].Origin, objs[i].Module = "database", ""
		}
	}
	if a := actions(Diff(objs, v, State{}))["g1medium"]; a != ActDetached {
		t.Fatalf("owner-owned: %s", a)
	}
	// a config object with the key wins
	objs[len(objs)-1].Origin = "config"
	if a := actions(Diff(objs, v, State{}))["g1medium"]; a != ActConfig {
		t.Fatalf("config: %s", a)
	}
}

func TestDiffNameCollision(t *testing.T) {
	v := mustParse(t, goodDecl())
	owner := []profiles.ObjectInfo{{Type: profiles.TypeProfile, Key: "mine", Name: "medium · my devices", Origin: "database"}}
	p := Diff(owner, v, State{ShortName: "direct play"})
	for _, e := range p.Entries {
		if e.LocalKey == "g1medium" && e.Name != "Medium · My devices (direct play)" {
			t.Fatalf("name %q", e.Name)
		}
	}
	for _, op := range p.Ops() {
		if op.Profile != nil && op.Profile.Name != "Medium · My devices (direct play)" {
			t.Fatalf("op name %q", op.Profile.Name)
		}
	}
}

func TestDiffAdoptedKeys(t *testing.T) {
	v := mustParse(t, goodDecl())
	owner := []profiles.ObjectInfo{{Type: profiles.TypeFormat, Key: "audiops5", Name: "Audio - PS5", Origin: "plugin", Module: mod, Local: "g1nosound", Hash: "old", Doc: []byte(`{}`)}}
	p := Diff(owner, v, State{Adopted: map[string]string{"g1nosound": "audiops5"}})
	if a := actions(p)["g1nosound"]; a != ActUpdate {
		t.Fatalf("adopted: %s", a)
	}
	for _, op := range p.Ops() {
		if op.Profile == nil {
			continue
		}
		for _, f := range op.Profile.Formats {
			if strings.HasSuffix(f.Format, "nosound") {
				t.Fatalf("score still names the generated key: %+v", op.Profile.Formats)
			}
		}
	}
}

func TestPlanFilter(t *testing.T) {
	v := mustParse(t, goodDecl())
	objs := applied(Diff(nil, v, State{}), nil)
	d := goodDecl()
	d.Formats = d.Formats[:2]
	d.Profiles[0].Scores = d.Profiles[0].Scores[:2]
	d.Profiles[0].Name = "Renamed"
	p := Diff(objs, mustParse(t, d), State{})
	held := p.Filter(func(e Entry) bool { return e.Action != ActRetire && e.Action != ActRetireKeep })
	if held.ID != p.ID || held.Count(ActRetire) != 0 || len(held.Ops()) != 1 || held.Ops()[0].Action != profiles.ActUpsert {
		t.Fatalf("%+v", held)
	}
}
