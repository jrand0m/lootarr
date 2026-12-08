// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package config

import (
	"slices"
	"strings"
	"testing"
)

func TestDefaultFilesOrder(t *testing.T) {
	got := defaultFiles(Inputs{Home: "/home/u"})
	want := []string{"/etc/lootarr/lootarr.yml", "/etc/lootarr/lootarr.yaml",
		"/home/u/.config/lootarr/lootarr.yml", "/home/u/.config/lootarr/lootarr.yaml", "lootarr.yml", "lootarr.yaml"}
	if !slices.Equal(got, want) {
		t.Fatalf("home: %v", got)
	}
	got = defaultFiles(Inputs{XDG: "/xdg"})
	want = []string{"/etc/lootarr/lootarr.yml", "/etc/lootarr/lootarr.yaml",
		"/xdg/lootarr/lootarr.yml", "/xdg/lootarr/lootarr.yaml", "lootarr.yml", "lootarr.yaml"}
	if !slices.Equal(got, want) {
		t.Fatalf("xdg: %v", got)
	}
}

// Every export starts with the format version, exactly once.
func TestExportCarriesTheVersionOnce(t *testing.T) {
	for name, args := range map[string][]string{
		"defaults": nil,
		"one key":  {"--log.level=debug"},
	} {
		y := string(mustLoad(t, inputs(args, nil, nil)).ExportYAML(ExportOptions{}))
		if strings.Count(y, "\nversion: 1\n") != 1 || !strings.HasPrefix(strings.TrimLeft(y, "\n"), "# Format version") {
			t.Errorf("%s:\n%s", name, y)
		}
	}
}

// One required variable is enough for the header that names it.
func TestExportHeaderNamesASingleVariable(t *testing.T) {
	c := mustLoad(t, inputs(nil, []string{"LOOTARR_INDEXERS_K_TYPE=torznab", "LOOTARR_INDEXERS_K_URL=http://x/api", "LOOTARR_INDEXERS_K_APIKEY=s"}, nil))
	y := string(c.ExportYAML(ExportOptions{}))
	if !strings.HasPrefix(y, "# lootarr configuration. Set these environment variables: LOOTARR_SECRET_INDEXERS_K_APIKEY\n") {
		t.Fatalf("%s", y)
	}
}

func TestBasePathShape(t *testing.T) {
	for _, bad := range []string{"/x/", "x", "x/"} {
		if checkBasePath(bad) == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	for _, good := range []string{"", "/x", "/a/b"} {
		if err := checkBasePath(good); err != nil {
			t.Errorf("%q: %v", good, err)
		}
	}
}

func TestCacheQualityStepAtLeastOne(t *testing.T) {
	if _, err := Load(inputs([]string{"--cache.images.degrade.qualityStep=0"}, nil, nil), testRegistry(t)); err == nil {
		t.Fatal("qualityStep 0 accepted")
	}
	mustLoad(t, inputs([]string{"--cache.images.degrade.qualityStep=1"}, nil, nil))
}
