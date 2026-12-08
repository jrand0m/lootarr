// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package providers

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the plugin's host model fixture and golden files")

// pluginTestdata is the direct-play module's testdata folder: the module
// tests run against this host model, and its golden declarations are
// decided here.
var pluginTestdata = filepath.Join("..", "..", "plugins", "direct-play-profiles", "testdata")

// The module's host model fixture must match this lootarr's host model.
func TestPluginHostFixtureIsCurrent(t *testing.T) {
	want, _ := json.MarshalIndent(HostModel(), "", "  ")
	want = append(want, '\n')
	path := filepath.Join(pluginTestdata, "host.json")
	if *update {
		if err := os.WriteFile(path, want, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != string(want) {
		t.Fatalf("%s is out of date: go test ./internal/providers -run TestPluginHostFixtureIsCurrent -update", path)
	}
}
