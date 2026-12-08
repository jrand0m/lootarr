// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/plugins/direct-play-profiles/catalogue"
)

// The shipped data passes every rule; the build fails otherwise.
func TestShippedData(t *testing.T) {
	d, err := loaded()
	if err != nil {
		t.Fatal(err)
	}
	if len(d.cat.Devices) < 45 || len(d.tiers.Tiers) != 4 {
		t.Fatalf("%d devices, %d tiers", len(d.cat.Devices), len(d.tiers.Tiers))
	}
	idx := d.cat.Index()
	known, sourced := 0, 0
	for _, dev := range idx {
		for _, r := range dev.Rows {
			if r.Known() {
				known++
				if s, ok := d.cat.Source(r.Source); ok && s.Checked != "" && s.URL != "" {
					sourced++
				}
			}
		}
	}
	if known == 0 || sourced != known {
		t.Fatalf("%d of %d known rows carry a source and a date", sourced, known)
	}
}

// Ids are never removed or reused: every id ever shipped is still there.
func TestNoDeviceRemoved(t *testing.T) {
	d, _ := loaded()
	idx := d.cat.Index()
	b, err := os.ReadFile("testdata/known-ids.txt")
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{}
	for _, line := range strings.Split(string(b), "\n") {
		if line = strings.TrimSpace(line); line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		listed[line] = true
		if _, ok := idx[line]; !ok {
			t.Errorf("device %s was removed; retire it instead", line)
		}
	}
	for id := range idx {
		if !listed[id] {
			t.Errorf("device %s is new: add it to testdata/known-ids.txt", id)
		}
	}
}

// Media-server and review sites are not sources.
func TestSourcesPolicy(t *testing.T) {
	d, _ := loaded()
	for _, s := range d.cat.Sources {
		for _, banned := range []string{"jellyfin", "plex.tv", "emby", "kodi", "review", "news"} {
			if strings.Contains(strings.ToLower(s.URL), banned) {
				t.Errorf("source %s (%s) is not a manufacturer or platform page", s.ID, s.URL)
			}
		}
	}
	base := d.cat.Index()["any"]
	if !base.Exclusive || base.Rows[catalogue.DimResolution].Value != 1080 {
		t.Errorf("any baseline %+v", base)
	}
}

func TestLoadRefusesBadData(t *testing.T) {
	if _, err := load([]byte(`{}`), tiersJSON); err == nil {
		t.Error("empty catalogue accepted")
	}
	if _, err := load([]byte(`nope`), tiersJSON); err == nil {
		t.Error("garbage accepted")
	}
	if _, err := load(devicesJSON, []byte(`{"schema":1,"tiers":[{"id":"x"}]}`)); err == nil {
		t.Error("bad tiers accepted")
	}
	if _, err := load(devicesJSON, []byte(`nope`)); err == nil {
		t.Error("garbage tiers accepted")
	}
}

func TestLoadReportsASingleProblem(t *testing.T) {
	cat, _ := catalogue.Decode(devicesJSON)
	cat.Version = ""
	b, _ := json.Marshal(cat)
	if _, err := load(b, tiersJSON); err == nil || !strings.Contains(err.Error(), "1 problems") {
		t.Fatalf("%v", err)
	}
	tt, _ := catalogue.DecodeTiers(tiersJSON)
	tt.Tiers[0].Label = ""
	tb, _ := json.Marshal(tt)
	if _, err := load(devicesJSON, tb); err == nil || !strings.Contains(err.Error(), "label") {
		t.Fatalf("%v", err)
	}
}
