// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package generator

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// host is lootarr's host model, kept current by a core test.
func host(t *testing.T) abi.HostModel {
	t.Helper()
	b, err := os.ReadFile("../testdata/host.json")
	if err != nil {
		t.Fatal(err)
	}
	var h abi.HostModel
	if err := json.Unmarshal(b, &h); err != nil {
		t.Fatal(err)
	}
	return h
}
