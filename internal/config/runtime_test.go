// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package config

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestUmaskDefaultAndOverride(t *testing.T) {
	reg := testRegistry(t)
	c, err := Load(inputs(nil, nil, nil), reg)
	if err != nil {
		t.Fatal(err)
	}
	if c.Data.Umask != 0o002 {
		t.Fatalf("default umask %o, want 002", c.Data.Umask)
	}
	c, err = Load(inputs([]string{"--data.umask=0027"}, nil, nil), reg)
	if err != nil {
		t.Fatal(err)
	}
	if c.Data.Umask != 0o027 {
		t.Fatalf("umask %o, want 027", c.Data.Umask)
	}
	for _, bad := range []string{"8", "abc", "1777", "-1"} {
		if _, err := Load(inputs([]string{"--data.umask=" + bad}, nil, nil), reg); err == nil || !strings.Contains(err.Error(), "octal") {
			t.Errorf("umask %q accepted: %v", bad, err)
		}
	}
}

func TestEgressAllow(t *testing.T) {
	reg := testRegistry(t)
	c, err := Load(inputs(nil, nil, nil), reg)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Server.EgressAllow) != 0 {
		t.Fatalf("default allow list %v, want empty", c.Server.EgressAllow)
	}
	env := []string{"LOOTARR_SERVER_EGRESSALLOW_0=api.example.org", "LOOTARR_SERVER_EGRESSALLOW_1=*.example.net",
		"LOOTARR_SERVER_EGRESSALLOW_2=10.0.0.0/8"}
	c, err = Load(inputs(nil, env, nil), reg)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"api.example.org", "*.example.net", "10.0.0.0/8"}; !slices.Equal(c.Server.EgressAllow, want) {
		t.Fatalf("allow list %v, want %v", c.Server.EgressAllow, want)
	}
	for _, bad := range []string{"http://x.org", "a/b", "*"} {
		if _, err := Load(inputs(nil, []string{"LOOTARR_SERVER_EGRESSALLOW_0=" + bad}, nil), reg); err == nil {
			t.Errorf("egress host %q accepted", bad)
		}
	}
}

func TestRateLearningDefaultsAndOverrides(t *testing.T) {
	reg := testRegistry(t)
	c, err := Load(inputs(nil, nil, nil), reg)
	if err != nil {
		t.Fatal(err)
	}
	if want := (RateLearning{Enabled: true, Headroom: 0.85, ProbeEvery: 168 * time.Hour}); c.Server.RateLearning != want {
		t.Fatalf("defaults %+v", c.Server.RateLearning)
	}
	c, err = Load(inputs([]string{"--server.rateLearning.enabled=false", "--server.rateLearning.headroom=0.5",
		"--server.rateLearning.probeEvery=0s"}, nil, nil), reg)
	if err != nil {
		t.Fatal(err)
	}
	if want := (RateLearning{Headroom: 0.5, ProbeEvery: -1}); c.Server.RateLearning != want {
		t.Fatalf("overrides %+v", c.Server.RateLearning)
	}
	for _, bad := range []string{"--server.rateLearning.headroom=1.5", "--server.rateLearning.headroom=x", "--server.rateLearning.probeEvery=-1h"} {
		if _, err := Load(inputs([]string{bad}, nil, nil), reg); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
}

func TestRotationDefaultsAndOverrides(t *testing.T) {
	reg := testRegistry(t)
	c, err := Load(inputs(nil, nil, nil), reg)
	if err != nil {
		t.Fatal(err)
	}
	if want := (Rotation{Mode: "off", Band: 10, ProbeShare: 0.1}); c.Rotation != want {
		t.Fatalf("defaults %+v", c.Rotation)
	}
	c, err = Load(inputs([]string{"--automation.rotation.mode=live", "--automation.rotation.band=1",
		"--automation.rotation.probeShare=0.5"}, nil, nil), reg)
	if err != nil {
		t.Fatal(err)
	}
	if want := (Rotation{Mode: "live", Band: 1, ProbeShare: 0.5}); c.Rotation != want {
		t.Fatalf("overrides %+v", c.Rotation)
	}
	if c, err = Load(inputs([]string{"--automation.rotation.band=100", "--automation.rotation.probeShare=0"}, nil, nil), reg); err != nil ||
		c.Rotation.Band != 100 || c.Rotation.ProbeShare != 0 {
		t.Fatalf("bounds %v %+v", err, c.Rotation)
	}
	for _, bad := range []string{"--automation.rotation.band=0", "--automation.rotation.band=101", "--automation.rotation.band=x",
		"--automation.rotation.probeShare=0.51", "--automation.rotation.probeShare=-0.1", "--automation.rotation.probeShare=x",
		"--automation.rotation.mode=on"} {
		if _, err := Load(inputs([]string{bad}, nil, nil), reg); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
}
