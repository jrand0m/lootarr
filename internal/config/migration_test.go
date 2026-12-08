// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sourcesYAML = `migration:
  sources:
    sonarr:
      type: sonarr
      url: http://sonarr:8989
      apiKey: ${env:SONARR_API_KEY}
    radarr4k:
      type: radarr
      url: https://radarr.example/base/
      apiKey: ${env:RADARR_API_KEY}
`

var sourcesEnv = []string{"SONARR_API_KEY=sonarr-secret-1", "RADARR_API_KEY=radarr-secret-2"}

func TestMigrationSourcesFromFileArgsAndEnvAreTheSame(t *testing.T) {
	file := mustLoad(t, inputs([]string{"--configFile=/c.yml"}, sourcesEnv, map[string]string{"/c.yml": sourcesYAML}))
	args := mustLoad(t, inputs([]string{
		"--migration.sources.sonarr.type=sonarr", "--migration.sources.sonarr.url=http://sonarr:8989",
		"--migration.sources.sonarr.apiKey=${env:SONARR_API_KEY}",
		"--migration.sources.radarr4k.type=radarr", "--migration.sources.radarr4k.url=https://radarr.example/base/",
		"--migration.sources.radarr4k.apiKey=${env:RADARR_API_KEY}",
	}, sourcesEnv, nil))
	env := mustLoad(t, inputs(nil, append([]string{
		"LOOTARR_MIGRATION_SOURCES_SONARR_TYPE=sonarr", "LOOTARR_MIGRATION_SOURCES_SONARR_URL=http://sonarr:8989",
		"LOOTARR_MIGRATION_SOURCES_SONARR_APIKEY=${env:SONARR_API_KEY}",
		"LOOTARR_MIGRATION_SOURCES_RADARR4K_TYPE=radarr", "LOOTARR_MIGRATION_SOURCES_RADARR4K_URL=https://radarr.example/base/",
		"LOOTARR_MIGRATION_SOURCES_RADARR4K_APIKEY=${env:RADARR_API_KEY}",
	}, sourcesEnv...), nil))
	for name, c := range map[string]*Config{"file": file, "args": args, "env": env} {
		if len(c.MigrationSources) != 2 {
			t.Fatalf("%s: %+v", name, c.MigrationSources)
		}
		s := c.MigrationSources["sonarr"]
		if s.Name != "sonarr" || s.Type != "sonarr" || s.URL != "http://sonarr:8989" || s.APIKey.Value() != "sonarr-secret-1" ||
			s.APIKey.Ref != "${env:SONARR_API_KEY}" {
			t.Fatalf("%s: %+v", name, s)
		}
		if r := c.MigrationSources["radarr4k"]; r.Type != "radarr" || r.APIKey.Value() != "radarr-secret-2" {
			t.Fatalf("%s: %+v", name, r)
		}
		if !Live("migration") {
			t.Fatal("the section reloads without a restart")
		}
	}
	if m := env.ManagedBy("migration.sources.sonarr.apiKey"); m == nil || m.Name != "LOOTARR_MIGRATION_SOURCES_SONARR_APIKEY" {
		t.Fatalf("env marker: %+v", m)
	}
	if m := file.ManagedBy("migration.sources.radarr4k.url"); m == nil || m.Kind != SourceFile || m.File != "/c.yml" {
		t.Fatalf("file marker: %+v", m)
	}
}

func TestMigrationSourceKeyFromAFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(p, []byte("from-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	in := inputs([]string{"--migration.sources.p.type=prowlarr", "--migration.sources.p.url=http://p:9696",
		"--migration.sources.p.apiKey=${file:" + p + "}"}, nil, nil)
	in.Resolver = OSResolver()
	if s := mustLoad(t, in).MigrationSources["p"]; s.APIKey.Value() != "from-file" || s.Type != "prowlarr" {
		t.Fatalf("%+v", s)
	}
}

func TestNoMigrationSourcesByDefault(t *testing.T) {
	if c := mustLoad(t, inputs(nil, nil, nil)); len(c.MigrationSources) != 0 {
		t.Fatalf("%+v", c.MigrationSources)
	}
}

func TestMigrationSourceErrorsNameTheKeyNeverTheValue(t *testing.T) {
	const key = "plain-secret-value-9"
	cases := map[string]struct {
		file, want string
	}{
		"type":     {"migration:\n  sources:\n    a:\n      type: readarr\n      url: http://a\n      apiKey: " + key + "\n", "migration.sources.a.type"},
		"no type":  {"migration:\n  sources:\n    a:\n      url: http://a\n      apiKey: " + key + "\n", "migration.sources.a.type"},
		"scheme":   {"migration:\n  sources:\n    a:\n      type: sonarr\n      url: ftp://" + key + "@a\n      apiKey: " + key + "\n", "migration.sources.a.url"},
		"no url":   {"migration:\n  sources:\n    a:\n      type: sonarr\n      apiKey: " + key + "\n", "migration.sources.a.url"},
		"no host":  {"migration:\n  sources:\n    a:\n      type: sonarr\n      url: http://\n      apiKey: " + key + "\n", "migration.sources.a.url"},
		"no key":   {"migration:\n  sources:\n    a:\n      type: sonarr\n      url: http://a\n", "migration.sources.a.apiKey"},
		"unset":    {"migration:\n  sources:\n    a:\n      type: sonarr\n      url: http://a\n      apiKey: ${env:NOT_SET_HERE}\n", "NOT_SET_HERE"},
		"bad name": {"migration:\n  sources:\n    My_Sonarr:\n      type: sonarr\n      url: http://a\n      apiKey: " + key + "\n", "My_Sonarr"},
	}
	for name, c := range cases {
		_, err := Load(inputs([]string{"--configFile=/c.yml"}, nil, map[string]string{"/c.yml": c.file}), testRegistry(t))
		if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "/c.yml:") {
			t.Errorf("%s: want %q with its location, got %v", name, c.want, err)
			continue
		}
		if strings.Contains(err.Error(), key) {
			t.Errorf("%s: the error echoes the key: %v", name, err)
		}
	}
}

func TestMigrationSourceKeyStaysOutOfExportAndWarnings(t *testing.T) {
	const key = "clear-text-key-7"
	file := "migration:\n  sources:\n    lidarr:\n      type: lidarr\n      url: http://lidarr:8686\n      apiKey: " + key + "\n"
	c := mustLoad(t, inputs([]string{"--configFile=/c.yml"}, nil, map[string]string{"/c.yml": file}))
	if c.MigrationSources["lidarr"].APIKey.Value() != key {
		t.Fatal("plain key not read")
	}
	if len(c.Warnings) != 1 || !strings.Contains(c.Warnings[0], "migration.sources.lidarr.apiKey") || strings.Contains(c.Warnings[0], key) {
		t.Fatalf("warnings: %v", c.Warnings)
	}
	y, e := string(c.ExportYAML(ExportOptions{})), string(c.ExportEnv(ExportOptions{}))
	if strings.Contains(y+e, key) || !strings.Contains(y, "${env:LOOTARR_SECRET_MIGRATION_SOURCES_LIDARR_APIKEY}") {
		t.Fatalf("export:\n%s\n%s", y, e)
	}
	ref := mustLoad(t, inputs([]string{"--configFile=/c.yml"}, sourcesEnv, map[string]string{"/c.yml": sourcesYAML}))
	if y := string(ref.ExportYAML(ExportOptions{})); !strings.Contains(y, "${env:SONARR_API_KEY}") || strings.Contains(y, "sonarr-secret-1") {
		t.Fatalf("export keeps the reference:\n%s", y)
	}
}

func TestMigrationSourcesAreInTheReference(t *testing.T) {
	var b strings.Builder
	for _, r := range NewSchema(testRegistry(t)).Reference().Rows {
		b.WriteString(r.Key() + " " + r.Env() + "\n")
	}
	for _, want := range []string{"migration.sources.<name>.type", "LOOTARR_MIGRATION_SOURCES_<NAME>_APIKEY", "migration.sources.<name>.url"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("reference lacks %s:\n%s", want, b.String())
		}
	}
	if len(MigrationSourceTypes) != 4 {
		t.Fatalf("%v", MigrationSourceTypes)
	}
}
