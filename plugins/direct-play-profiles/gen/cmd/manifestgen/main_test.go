// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestRunWritesTheManifest(t *testing.T) {
	out := filepath.Join(t.TempDir(), "manifest.json")
	if err := run("../../..", out); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(out)
	want, _ := os.ReadFile("../../../manifest.json")
	if !bytes.Equal(got, want) {
		t.Fatal("manifest.json is out of date: run go generate")
	}
	if run(t.TempDir(), out) == nil {
		t.Error("missing data accepted")
	}
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "data"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "data", "devices.json"), []byte("{}"), 0o644)
	if run(dir, out) == nil {
		t.Error("missing tiers accepted")
	}
	_ = os.WriteFile(filepath.Join(dir, "data", "tiers.json"), []byte("{}"), 0o644)
	if run(dir, filepath.Join(dir, "nope", "m.json")) == nil {
		t.Error("bad data accepted")
	}
}
