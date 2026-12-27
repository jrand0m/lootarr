// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package config

import (
	"strings"
	"testing"
	"time"
)

func TestImportScanIntervalDefaultsChecksAndEnv(t *testing.T) {
	reg := testRegistry(t)
	c, err := Load(inputs(nil, nil, nil), reg)
	if err != nil {
		t.Fatal(err)
	}
	if c.Import.ScanInterval != 12*time.Hour {
		t.Errorf("default %v", c.Import.ScanInterval)
	}
	if !Live("import") {
		t.Error("the import section applies without a restart")
	}
	for arg, want := range map[string]time.Duration{"--import.scanInterval=0": 0, "--import.scanInterval=1h": time.Hour,
		"--import.scanInterval=48h": 48 * time.Hour} {
		c, err := Load(inputs([]string{arg}, nil, nil), reg)
		if err != nil || c.Import.ScanInterval != want {
			t.Errorf("%s: %v %v", arg, c.Import.ScanInterval, err)
		}
	}
	c, err = Load(inputs(nil, []string{"LOOTARR_IMPORT_SCANINTERVAL=6h"}, nil), reg)
	if err != nil || c.Import.ScanInterval != 6*time.Hour {
		t.Errorf("env: %v %v", c.Import.ScanInterval, err)
	}
	for _, bad := range []string{"--import.scanInterval=30m", "--import.scanInterval=-1h", "--import.scanInterval=59m59s"} {
		_, err := Load(inputs([]string{bad}, nil, nil), reg)
		if err == nil || !strings.Contains(err.Error(), "import.scanInterval") {
			t.Errorf("%s: %v", bad, err)
		}
	}
	if y := string(c.ExportYAML(ExportOptions{Full: true})); !strings.Contains(y, "scanInterval: 6h") {
		t.Errorf("export lacks the key:\n%s", y)
	}
}

func TestWaitForStorageIsOnUntilTurnedOff(t *testing.T) {
	reg := testRegistry(t)
	if c, err := Load(inputs(nil, nil, nil), reg); err != nil || !c.Import.WaitForStorage {
		t.Fatal("default", err)
	}
	if c, err := Load(inputs([]string{"--import.waitForStorage=false"}, nil, nil), reg); err != nil || c.Import.WaitForStorage {
		t.Fatal("off", err)
	}
}
