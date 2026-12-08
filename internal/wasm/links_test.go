// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package wasm

import (
	"context"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/wasm/wasmtest"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// rawModule is a wasm header followed by the given (id, body) sections.
func rawModule(sections ...[]byte) []byte {
	out := []byte{0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00}
	for _, s := range sections {
		out = append(out, s[0], byte(len(s)-1))
		out = append(out, s[1:]...)
	}
	return out
}

func importEntry(mod, name string, desc ...byte) []byte {
	b := append([]byte{byte(len(mod))}, mod...)
	b = append(b, byte(len(name)))
	b = append(b, name...)
	return append(b, desc...)
}

func TestLinkChecksImportDetails(t *testing.T) {
	e := engine(t)
	man := wasmtest.HostileManifest()
	// one imported memory
	memory := rawModule(append([]byte{2, 1}, importEntry("env", "memory", 0x02, 0x00, 0x01)...))
	// the host log function with the right parameters but no result
	typ := []byte{1, 1, 0x60, 2, 0x7f, 0x7f, 0}
	halfSig := rawModule(typ, append([]byte{2, 1}, importEntry(abi.HostModule, abi.HostLog, 0x00, 0x00)...))
	for want, module := range map[string][]byte{
		"imports a memory": memory,
		"imports lootarr_v1.log with the wrong signature": halfSig,
	} {
		if _, err := e.Load(context.Background(), module, man); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", want, err)
		}
	}
}

func TestManifestKindRules(t *testing.T) {
	base := func(kind string, kinds ...string) abi.Manifest {
		return abi.Manifest{ID: "x", Version: "1.0.0", Name: "X", ABIVersion: abi.Version, Kind: kind, Kinds: kinds}
	}
	for name, c := range map[string]struct {
		m    abi.Manifest
		want string // "" = no kind problem
	}{
		"kinds only":           {base("", "downloader"), ""},
		"kind and same kinds":  {base("downloader", "downloader"), ""},
		"kind only":            {base("downloader"), ""},
		"kind and other kinds": {base("indexer", "downloader"), "kinds: a module implements exactly one kind"},
		"two kinds":            {base("", "downloader", "indexer"), "kinds: a module implements exactly one kind"},
		"no kind at all":       {base(""), `kind: "" is not a kind`},
	} {
		got := CheckManifest(c.m).Error()
		hasKindProblem := strings.Contains(got, "kind")
		if c.want == "" && hasKindProblem || c.want != "" && !strings.Contains(got, c.want) {
			t.Errorf("%s: %q", name, got)
		}
	}
}
