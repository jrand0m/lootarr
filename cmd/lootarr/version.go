// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package main

import (
	"encoding/json"
	"fmt"

	"github.com/jrand0m/lootarr/internal/buildinfo"
)

func init() { commandFlags["json"] = true }

// printVersion prints the version, or with --json the full build provenance.
func (c cli) printVersion() int {
	info := buildinfo.Get(version)
	if !c.has("json") {
		fmt.Fprintln(c.stdout, "lootarr", info.Version)
		return 0
	}
	b, _ := json.MarshalIndent(info, "", "  ")
	fmt.Fprintln(c.stdout, string(b))
	return 0
}
