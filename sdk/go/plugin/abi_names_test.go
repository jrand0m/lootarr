// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package plugin_test

import (
	"os"
	"regexp"
	"slices"
	"testing"

	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// The wasip1 directives must be literals, so this test keeps them equal to the
// abi constants the host checks.
func TestWasip1DirectivesMatchABIConstants(t *testing.T) {
	src, err := os.ReadFile("abi_wasip1.go")
	if err != nil {
		t.Fatal(err)
	}
	imports := regexp.MustCompile(`(?m)^//go:wasmimport (\S+) (\S+)$`).FindAllStringSubmatch(string(src), -1)
	if len(imports) == 0 {
		t.Fatal("no wasmimport directives")
	}
	for _, m := range imports {
		if m[1] != abi.HostModule {
			t.Errorf("import %s.%s: module is not %s", m[1], m[2], abi.HostModule)
		}
	}
	var exports []string
	for _, m := range regexp.MustCompile(`(?m)^//go:wasmexport (\S+)$`).FindAllStringSubmatch(string(src), -1) {
		exports = append(exports, m[1])
	}
	want := []string{abi.ExportMarker, abi.ExportAlloc, abi.ExportFree, abi.ExportCall}
	if !slices.Equal(exports, want) {
		t.Fatalf("exports %v, want %v", exports, want)
	}
}

func TestABINames(t *testing.T) {
	got := []string{abi.HostModule, abi.ExportMarker, abi.ExportAlloc, abi.ExportFree, abi.ExportCall, abi.ManifestSection}
	want := []string{"lootarr_v1", "lootarr_abi_v1", "lootarr_alloc", "lootarr_free", "lootarr_call", "lootarr.manifest"}
	if !slices.Equal(got, want) {
		t.Fatalf("ABI names %v, want %v", got, want)
	}
}
