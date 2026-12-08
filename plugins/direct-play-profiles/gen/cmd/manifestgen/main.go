// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Command manifestgen writes manifest.json from the device data (run by go
// generate in the module directory).
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/jrand0m/lootarr/plugins/direct-play-profiles/gen"
)

func main() {
	if err := run(".", "manifest.json"); err != nil {
		fmt.Fprintln(os.Stderr, "manifestgen:", err)
		os.Exit(1)
	}
}

// run reads the data under dir and writes the manifest to out.
func run(dir, out string) error {
	devices, err := os.ReadFile(filepath.Join(dir, "data", "devices.json"))
	if err != nil {
		return err
	}
	tiers, err := os.ReadFile(filepath.Join(dir, "data", "tiers.json"))
	if err != nil {
		return err
	}
	b, err := gen.FromData(devices, tiers)
	if err != nil {
		return err
	}
	return os.WriteFile(out, b, 0o644)
}
