// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package config

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/plugin"
)

func TestPluginListEntriesAreChecked(t *testing.T) {
	reg := plugin.NewRegistry()
	reg.MustRegister(plugin.Registration{New: func(plugin.Instance) (any, error) { return nil, nil }, Manifest: plugin.Manifest{
		ID: "qbittorrent", Kind: plugin.KindDownloader, APIVersion: plugin.APIVersion, Name: "qBittorrent",
		Settings: []plugin.Field{
			{Key: "url", Type: plugin.FieldURL, Required: true},
			{Key: "pathMap", Type: plugin.FieldList, Check: plugin.CheckPathRule},
		},
	}})
	file := `version: 1
downloadClients:
  qbit:
    type: qbittorrent
    url: http://q
    pathMap:
      - /downloads=/data/downloads
      - not-a-mapping
`
	_, err := Load(inputs([]string{"--configFile=/c.yml"}, nil, map[string]string{"/c.yml": file}), reg)
	var errs Errors
	if !errors.As(err, &errs) || len(errs) != 1 || errs[0].Path != "downloadClients.qbit.pathMap.1" ||
		!strings.Contains(err.Error(), "remote=local") {
		t.Fatalf("want one error on the bad entry, got %v", err)
	}
	ok := strings.Replace(file, "      - not-a-mapping\n", "", 1)
	cfg, err := Load(inputs([]string{"--configFile=/c.yml"}, nil, map[string]string{"/c.yml": ok}), reg)
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Instances["downloadClients"]["qbit"].Settings.Strings("pathMap"); len(got) != 1 || got[0] != "/downloads=/data/downloads" {
		t.Fatalf("pathMap %v", got)
	}
}

func TestPluginFieldWarningsBecomeConfigWarnings(t *testing.T) {
	reg := plugin.NewRegistry()
	reg.MustRegister(plugin.Registration{New: func(plugin.Instance) (any, error) { return nil, nil }, Manifest: plugin.Manifest{
		ID: "feed", Kind: plugin.KindIndexer, APIVersion: plugin.APIVersion, Name: "Feed",
		Settings: []plugin.Field{{Key: "url", Type: plugin.FieldURL, Required: true, Warn: func(s string) string {
			if strings.HasSuffix(s, "/all") {
				return "points at every indexer at once"
			}
			return ""
		}}},
	}})
	file := "version: 1\nindexers:\n  c:\n    type: feed\n    url: http://x/all\n  b:\n    type: feed\n    url: http://x/one\n  a:\n    type: feed\n    url: http://y/all\n"
	cfg, err := Load(inputs([]string{"--configFile=/c.yml"}, nil, map[string]string{"/c.yml": file}), reg)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"indexers.a.url (/c.yml:11:10): points at every indexer at once", "indexers.c.url (/c.yml:5:10): points at every indexer at once"}
	if !slices.Equal(cfg.Warnings, want) {
		t.Fatalf("warnings %q", cfg.Warnings)
	}
}
