// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package config

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

// entryRegistry has one plugin per section the web UI edits.
func entryRegistry(t *testing.T) *plugin.Registry {
	t.Helper()
	reg := plugin.NewRegistry()
	nop := func(plugin.Instance) (any, error) { return nil, nil }
	reg.MustRegister(plugin.Registration{New: nop, Manifest: plugin.Manifest{
		ID: "qbit", Kind: plugin.KindDownloader, APIVersion: plugin.APIVersion, Name: "qBittorrent",
		Settings: []plugin.Field{
			{Key: "url", Type: plugin.FieldURL, Required: true},
			{Key: "username", Type: plugin.FieldText},
			{Key: "password", Type: plugin.FieldSecret},
			{Key: "categories", Type: plugin.FieldMap},
			{Key: "pathMap", Type: plugin.FieldList},
			{Key: "port", Type: plugin.FieldNumber, Min: f64(1)},
			{Key: "ssl", Type: plugin.FieldBool, Default: false},
		},
	}})
	reg.MustRegister(plugin.Registration{New: nop, Manifest: plugin.Manifest{
		ID: "native", Kind: plugin.KindNotifier, APIVersion: plugin.APIVersion, Name: "Native",
		Settings: []plugin.Field{{Key: "urls", Type: plugin.FieldList, Secret: true, Required: true}},
	}})
	reg.MustRegister(plugin.Registration{New: nop, Manifest: plugin.Manifest{
		ID: "torznab", Kind: plugin.KindIndexer, APIVersion: plugin.APIVersion, Name: "Torznab",
		Settings: []plugin.Field{{Key: "url", Type: plugin.FieldURL, Required: true}, {Key: "apiKey", Type: plugin.FieldSecret}},
	}})
	return reg
}

func qbitEntry() Entry {
	return Entry{Section: "downloadClients", Key: "qbit2", Plugin: "qbit", Name: "Second", Enabled: true, Values: map[string]any{
		"url": "http://qbit:8080", "username": "admin", "password": "s3cret",
		"categories": map[string]any{"tv": "tv-lootarr", "movie": "movies"}, "pathMap": []any{"/downloads:/data"},
		"port": float64(8080), "ssl": true,
	}}
}

const qbitFile = `downloadClients:
  qbit2:
    type: qbit
    name: Second
    url: http://qbit:8080
    username: admin
    password: s3cret
    categories: {tv: tv-lootarr, movie: movies}
    pathMap: ["/downloads:/data"]
    port: 8080
    ssl: true
`

func sameInstance(t *testing.T, got, want Instance) {
	t.Helper()
	if got.Section != want.Section || got.Key != want.Key || got.Type != want.Type || got.Name != want.Name ||
		got.Enabled != want.Enabled || !reflect.DeepEqual(got.Settings, want.Settings) {
		t.Fatalf("instance:\n got %+v\nwant %+v", got, want)
	}
}

func TestCheckEntryYieldsTheInstanceAFileWithThatEntryYields(t *testing.T) {
	reg := entryRegistry(t)
	got, errs := CheckEntry(reg, qbitEntry())
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	c, err := Load(inputs([]string{"--configFile=/c.yml"}, nil, map[string]string{"/c.yml": qbitFile}), reg)
	if err != nil {
		t.Fatal(err)
	}
	sameInstance(t, got, c.Instances["downloadClients"]["qbit2"])
	if got.Settings["password"] != "s3cret" || got.Loc != (Location{}) {
		t.Fatalf("%#v %v", got.Settings["password"], got.Loc)
	}
}

func TestCheckEntryNamesEachRefusedField(t *testing.T) {
	reg := entryRegistry(t)
	cases := []struct {
		name  string
		edit  func(*Entry)
		field string
		msg   string
	}{
		{"unknown field", func(e *Entry) { e.Values["colour"] = "red" }, "colour", "unknown key"},
		{"wrong type", func(e *Entry) { e.Values["port"] = "eighty" }, "port", "must be a number"},
		{"out of range", func(e *Entry) { e.Values["port"] = float64(0) }, "port", "must be ≥ 1"},
		{"wrong bool", func(e *Entry) { e.Values["ssl"] = "yes" }, "ssl", "must be true or false"},
		{"missing required", func(e *Entry) { delete(e.Values, "url") }, "url", "is required"},
		{"empty required", func(e *Entry) { e.Values["url"] = "" }, "url", "is required"},
		{"unknown plugin", func(e *Entry) { e.Plugin = "gone" }, "plugin", "unknown downloader plugin"},
		{"plugin of another kind", func(e *Entry) { e.Plugin = "native" }, "plugin", "unknown downloader plugin"},
		{"env reference", func(e *Entry) { e.Values["password"] = "${env:HOME}" }, "password", "references work only in the config file"},
		{"file reference", func(e *Entry) { e.Values["pathMap"] = []any{"${file:/etc/passwd}"} }, "pathMap.0", "references work only in the config file"},
		{"reference in a map", func(e *Entry) { e.Values["categories"] = map[string]any{"tv": " ${env:X} "} }, "categories.tv", "references work only in the config file"},
		{"bad key", func(e *Entry) { e.Key = "Bad Key" }, "key", "object key"},
		{"unknown section", func(e *Entry) { e.Section = "nowhere" }, "section", "unknown section"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := qbitEntry()
			tc.edit(&e)
			_, errs := CheckEntry(reg, e)
			if len(errs) == 0 {
				t.Fatal("accepted")
			}
			if errs[0].Path != tc.field || !strings.Contains(errs[0].Msg, tc.msg) {
				t.Fatalf("%+v", errs)
			}
		})
	}
}

func notifierEntry() Entry {
	return Entry{Section: "notifications", Key: "phone", Plugin: "native", Enabled: true, Values: map[string]any{
		"urls": []any{"ntfy://user:pw@ntfy.sh/topic", "pushover://token@user"}, "on": []any{"grab", "import"},
		"template": map[string]any{"title": "[lootarr] {{.Title}}"},
	}}
}

func TestCheckEntryChecksNotifierTemplatesGroupsAndSecretLists(t *testing.T) {
	reg := entryRegistry(t)
	inst, errs := CheckEntry(reg, notifierEntry())
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	if got := inst.Settings.Strings("urls"); len(got) != 2 || got[0] != "ntfy://user:pw@ntfy.sh/topic" {
		t.Fatalf("urls %v", got)
	}
	if got := inst.Settings.Strings("on"); len(got) != 2 {
		t.Fatalf("on %v", got)
	}
	e := notifierEntry()
	e.Values["template"] = map[string]any{"body": "{{.Nope"}
	if _, errs := CheckEntry(reg, e); len(errs) == 0 || errs[0].Path != "template.body" {
		t.Fatalf("bad template: %v", errs)
	}
	e = notifierEntry()
	e.Values["on"] = []any{"everything"}
	if _, errs := CheckEntry(reg, e); len(errs) == 0 || errs[0].Path != "on.0" {
		t.Fatalf("bad group: %v", errs)
	}
}

func TestSecretListsInAFileAcceptReferences(t *testing.T) {
	reg := entryRegistry(t)
	file := "notifications:\n  phone:\n    type: native\n    urls: [\"${env:PHONE_URL}\", \"ntfy://h/t\"]\n"
	c, err := Load(inputs([]string{"--configFile=/c.yml"}, []string{"PHONE_URL=ntfy://x/y"}, map[string]string{"/c.yml": file}), reg)
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Instances["notifications"]["phone"].Settings.Strings("urls"); !reflect.DeepEqual(got, []string{"ntfy://x/y", "ntfy://h/t"}) {
		t.Fatalf("%v", got)
	}
	if strings.Contains(string(c.ExportYAML(ExportOptions{})), "ntfy://") {
		t.Fatal("a secret list was exported in clear")
	}
}

func loadFile(t *testing.T, reg *plugin.Registry, file string) *Config {
	t.Helper()
	c, err := Load(inputs([]string{"--configFile=/c.yml"}, nil, map[string]string{"/c.yml": file}), reg)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestWithEntriesAddsWhatTheConfigLacksAndTheConfigWins(t *testing.T) {
	reg := entryRegistry(t)
	c := loadFile(t, reg, "downloadClients:\n  qbit:\n    type: qbit\n    url: http://file:1\n")
	shadowed := qbitEntry()
	shadowed.Key = "qbit"
	gone := qbitEntry()
	gone.Key, gone.Plugin = "old", "removed"
	out, errs := c.WithEntries([]Entry{qbitEntry(), shadowed, notifierEntry(), gone})
	if len(errs) != 1 || errs[0].Key != "old" || errs[0].Section != "downloadClients" || !strings.Contains(errs[0].Error(), "removed") {
		t.Fatalf("errors %v", errs)
	}
	if out.Instances["downloadClients"]["qbit"].Settings["url"] != "http://file:1" {
		t.Fatal("the stored entry won over the config")
	}
	if out.Instances["downloadClients"]["qbit2"].Settings["password"] != "s3cret" || out.Instances["notifications"]["phone"].Type != "native" {
		t.Fatalf("%v", out.Instances)
	}
	if out.ManagedBy("downloadClients.qbit2") != nil || out.Instances["downloadClients"]["qbit2"].Loc != (Location{}) {
		t.Fatal("a stored entry is managed")
	}
	if _, ok := c.Instances["downloadClients"]["qbit2"]; ok || len(c.Instances["notifications"]) != 0 {
		t.Fatal("WithEntries changed its receiver")
	}
	if strings.Contains(string(c.ExportYAML(ExportOptions{})), "qbit2") {
		t.Fatal("WithEntries changed the receiver's tree")
	}
	if same, _ := c.WithEntries(nil); same != c {
		t.Fatal("no entries should return the config itself")
	}
}

func TestWithEntriesOnAConfigWithoutSchemaReportsEveryEntry(t *testing.T) {
	c := &Config{}
	out, errs := c.WithEntries([]Entry{qbitEntry()})
	if len(errs) != 1 || out.Instances["downloadClients"]["qbit2"].Key != "" {
		t.Fatalf("%v %v", errs, out.Instances)
	}
}

func TestTheExportOfStoredEntriesUsesReferencesAndLoadsBack(t *testing.T) {
	reg := entryRegistry(t)
	c := loadFile(t, reg, "log:\n  level: info\n")
	indexer := Entry{Section: "indexers", Key: "ui", Plugin: "torznab", Enabled: true, Values: map[string]any{"url": "http://ix", "apiKey": "k3y"}}
	out, errs := c.WithEntries([]Entry{qbitEntry(), notifierEntry(), indexer})
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	y := string(out.ExportYAML(ExportOptions{}))
	vars := map[string]string{
		"LOOTARR_SECRET_DOWNLOADCLIENTS_QBIT2_PASSWORD": "s3cret", "LOOTARR_SECRET_INDEXERS_UI_APIKEY": "k3y",
		"LOOTARR_SECRET_NOTIFICATIONS_PHONE_URLS_0": "ntfy://user:pw@ntfy.sh/topic", "LOOTARR_SECRET_NOTIFICATIONS_PHONE_URLS_1": "pushover://token@user",
	}
	var environ []string
	for name, v := range vars {
		if !strings.Contains(y, "${env:"+name+"}") || !strings.Contains(strings.SplitN(y, "\n", 2)[0], name) {
			t.Fatalf("%s missing from the export or its header:\n%s", name, y)
		}
		if strings.Contains(y, v) {
			t.Fatalf("secret %s in clear:\n%s", name, y)
		}
		environ = append(environ, name+"="+v)
	}
	back, err := Load(inputs([]string{"--configFile=/x.yml"}, environ, map[string]string{"/x.yml": y}), reg)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []struct {
		section string
		key     domain.ObjectKey
	}{{"downloadClients", "qbit2"}, {"notifications", "phone"}, {"indexers", "ui"}} {
		sameInstance(t, back.Instances[s.section][s.key], out.Instances[s.section][s.key])
	}

	env := string(out.ExportEnv(ExportOptions{}))
	var lines []string
	for _, l := range strings.Split(strings.TrimSpace(env), "\n") {
		name, v, _ := strings.Cut(l, "=")
		if secret, ok := vars["LOOTARR_SECRET_"+strings.TrimPrefix(name, "LOOTARR_")]; ok {
			if v != "" {
				t.Fatalf("secret in the env export: %s", l)
			}
			v = secret
		}
		lines = append(lines, name+"="+v)
	}
	fromEnv, err := Load(inputs(nil, lines, nil), reg)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []struct {
		section string
		key     domain.ObjectKey
	}{{"downloadClients", "qbit2"}, {"notifications", "phone"}, {"indexers", "ui"}} {
		sameInstance(t, fromEnv.Instances[s.section][s.key], out.Instances[s.section][s.key])
	}
}

func TestEachEntryOfASecretListPassesTheFieldCheck(t *testing.T) {
	reg := plugin.NewRegistry()
	reg.MustRegister(plugin.Registration{New: func(plugin.Instance) (any, error) { return nil, nil }, Manifest: plugin.Manifest{
		ID: "checked", Kind: plugin.KindNotifier, APIVersion: plugin.APIVersion, Name: "Checked",
		Settings: []plugin.Field{{Key: "urls", Type: plugin.FieldList, Secret: true, Required: true, Check: func(s string) error {
			if !strings.Contains(s, "://") {
				return errors.New("not a service URL")
			}
			return nil
		}}},
	}})
	e := Entry{Section: "notifications", Key: "phone", Plugin: "checked", Enabled: true, Values: map[string]any{"urls": []any{"ntfy://h/t", "nonsense"}}}
	if _, errs := CheckEntry(reg, e); len(errs) != 1 || errs[0].Path != "urls.1" || !strings.Contains(errs[0].Msg, "not a service URL") {
		t.Fatalf("%+v", errs)
	}
	file := "notifications:\n  phone:\n    type: checked\n    urls: [\"${env:PHONE_URL}\"]\n"
	if _, err := Load(inputs([]string{"--configFile=/c.yml"}, []string{"PHONE_URL=nonsense"}, map[string]string{"/c.yml": file}), reg); err == nil ||
		!strings.Contains(err.Error(), "not a service URL") {
		t.Fatalf("a referenced value skipped the check: %v", err)
	}
}

func TestStoredNumbersKeepEveryDecimal(t *testing.T) {
	reg := plugin.NewRegistry()
	reg.MustRegister(plugin.Registration{New: func(plugin.Instance) (any, error) { return nil, nil }, Manifest: plugin.Manifest{
		ID: "ratio", Kind: plugin.KindDownloader, APIVersion: plugin.APIVersion, Name: "Ratio",
		Settings: []plugin.Field{{Key: "url", Type: plugin.FieldURL, Required: true}, {Key: "ratio", Type: plugin.FieldNumber}},
	}})
	inst, errs := CheckEntry(reg, Entry{Section: "downloadClients", Key: "r", Plugin: "ratio", Enabled: true,
		Values: map[string]any{"url": "http://h", "ratio": 0.25}})
	if len(errs) > 0 || inst.Settings["ratio"] != 0.25 {
		t.Fatalf("%v %v", inst.Settings, errs)
	}
}
