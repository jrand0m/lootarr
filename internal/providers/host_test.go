// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package providers

import (
	"slices"
	"testing"

	"github.com/jrand0m/lootarr/sdk/go/abi"
)

func TestHostModel(t *testing.T) {
	h := HostModel()
	if h.Model != 1 || h.SizeUnit != "MB/min" || h.Limits != (abi.HostLimits{Formats: 64, Profiles: 32, ConditionsPerFormat: 40, ExplainLines: 200}) {
		t.Fatalf("%+v", h)
	}
	for kind, want := range map[string]string{"codec": "h265", "audio": "eac3", "hdr": "hdr10+", "resolution": "2160",
		"source": "remux", "modifier": "disc", "channels": "5.1", "container": "mkv", "bitdepth": "10", "dvfallback": "none"} {
		if !slices.Contains(h.Conditions[kind], want) {
			t.Errorf("%s lacks %s: %v", kind, want, h.Conditions[kind])
		}
	}
	if !slices.Equal(h.Conditions[abi.ConditionRegex], []string{"title"}) {
		t.Errorf("regex kinds %v", h.Conditions[abi.ConditionRegex])
	}
	for _, k := range []string{"language", "flag", "size", "year", "group", "title"} {
		if _, ok := h.Conditions[k]; ok {
			t.Errorf("%s must not be offered to providers", k)
		}
	}
	var found bool
	for _, q := range h.Qualities {
		if q.ID == "unknown" {
			t.Error("qualities below the floor are not offered")
		}
		if q.ID == "webdl-1080p" {
			found = q.Resolution == 1080 && q.Source == "webdl"
		}
	}
	if !found {
		t.Errorf("webdl-1080p missing or wrong: %+v", h.Qualities)
	}
}

func TestHostHashIsStable(t *testing.T) {
	a, b := HostHash(HostModel()), HostHash(HostModel())
	if a != b || len(a) != 64 {
		t.Fatalf("%s %s", a, b)
	}
	h := HostModel()
	h.Conditions["codec"] = h.Conditions["codec"][1:]
	if HostHash(h) == a {
		t.Error("a changed model must change the hash")
	}
}

func TestKeys(t *testing.T) {
	cases := map[string]string{"directplayprofiles": "directplayprofilx", "abc": "abcx", "a1b2": "a1b2x"}
	for id, want := range cases {
		if got := Prefix(id); got != want {
			t.Errorf("Prefix(%s) = %s, want %s", id, got, want)
		}
	}
	if k := StoredKey("directplayprofiles", "g1medium"); k != "directplayprofilxg1medium" {
		t.Errorf("stored %s", k)
	}
	if l, ok := LocalKey("directplayprofiles", "directplayprofilxg1medium"); !ok || l != "g1medium" {
		t.Errorf("local %s %v", l, ok)
	}
	if _, ok := LocalKey("directplayprofiles", "hd1080p"); ok {
		t.Error("a key without the prefix has no local key")
	}
	if _, ok := LocalKey("abc", "abcx"); ok {
		t.Error("the bare prefix is no key")
	}
}
