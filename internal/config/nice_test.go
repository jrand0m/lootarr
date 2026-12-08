// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package config

import (
	"testing"
	"time"
)

func TestNiceIndexingDefaultsAndOverrides(t *testing.T) {
	reg := testRegistry(t)
	c, err := Load(inputs(nil, nil, nil), reg)
	if err != nil {
		t.Fatal(err)
	}
	want := NiceIndexing{Enabled: true, QuietFor: 30 * time.Second, WaitAtMost: 2 * time.Minute, KeepResults: 24 * time.Hour,
		RefreshSwarmAfter: time.Hour, MaxResults: 2000, SeriesResults: 300}
	if c.NiceIndexing != want {
		t.Fatalf("defaults %+v", c.NiceIndexing)
	}
	c, err = Load(inputs([]string{"--automation.niceIndexing.enabled=false", "--automation.niceIndexing.quietFor=10s",
		"--automation.niceIndexing.waitAtMost=5m", "--automation.niceIndexing.keepResults=48h", "--automation.niceIndexing.maxResults=10",
		"--automation.niceIndexing.seriesResults=1000", "--automation.niceIndexing.refreshSwarmAfter=0s"}, nil, nil), reg)
	if err != nil {
		t.Fatal(err)
	}
	want = NiceIndexing{QuietFor: 10 * time.Second, WaitAtMost: 5 * time.Minute, KeepResults: 48 * time.Hour, MaxResults: 10, SeriesResults: 1000}
	if c.NiceIndexing != want {
		t.Fatalf("overrides %+v", c.NiceIndexing)
	}
	for _, bad := range []string{"--automation.niceIndexing.quietFor=0s", "--automation.niceIndexing.waitAtMost=-1m",
		"--automation.niceIndexing.keepResults=0s", "--automation.niceIndexing.maxResults=0", "--automation.niceIndexing.maxResults=100001",
		"--automation.niceIndexing.seriesResults=0", "--automation.niceIndexing.seriesResults=1001", "--automation.niceIndexing.refreshSwarmAfter=-1h"} {
		if _, err := Load(inputs([]string{bad}, nil, nil), reg); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
}
