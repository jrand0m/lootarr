// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package config

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

const lifecycleClient = `downloadClients:
  qbit:
    type: qbittorrent
    url: http://qbit:8080
`

func lifecycleLoad(t *testing.T, yml string) (*Config, error) {
	t.Helper()
	return Load(inputs([]string{"--configFile=/c.yml"}, nil, map[string]string{"/c.yml": yml}), testRegistry(t))
}

func TestTorrentLifecycleDefaults(t *testing.T) {
	l := mustLoad(t, inputs(nil, nil, nil)).TorrentLifecycle
	if l.Interval != 15*time.Minute || l.CompareRate != 64<<20 || l.CompareBudget != 32<<30 || l.ExportsPerRun != 100 || len(l.Clients) != 0 {
		t.Fatalf("defaults: %+v", l)
	}
	got := l.Effective("qbit")
	want := ClientLifecycle{AutoRemove: true, KeepSeeding: []string{"lan", ShareCategory}, SeedQueueLimit: SeedQueueLimit{}}
	if got.AutoRemove != want.AutoRemove || !slices.Equal(got.KeepSeeding, want.KeepSeeding) || got.SeedQueueLimit != want.SeedQueueLimit {
		t.Fatalf("client without an entry: %+v", got)
	}
	if ShareCategory != "lootarr-share" || got.SeedQueueLimit.String() != "client" {
		t.Fatalf("share category %q, limit %q", ShareCategory, got.SeedQueueLimit)
	}
}

func TestTorrentLifecycleFileValues(t *testing.T) {
	c, err := lifecycleLoad(t, lifecycleClient+`automation:
  torrentLifecycle:
    interval: 30m
    compareRate: 8MiB
    compareBudget: 0
    exportsPerRun: 0
    clients:
      qbit:
        autoRemove: false
        keepSeeding: [archive, longterm]
        seedQueueLimit: 48h
`)
	if err != nil {
		t.Fatal(err)
	}
	l := c.TorrentLifecycle
	if l.Interval != 30*time.Minute || l.CompareRate != 8<<20 || l.CompareBudget != 0 || l.ExportsPerRun != 0 {
		t.Fatalf("values: %+v", l)
	}
	got := l.Effective("qbit")
	if got.AutoRemove || !slices.Equal(got.KeepSeeding, []string{"archive", "longterm", ShareCategory}) ||
		got.SeedQueueLimit != (SeedQueueLimit{Fixed: 48 * time.Hour}) {
		t.Fatalf("configured client: %+v", got)
	}
}

func TestTorrentLifecycleEnvValues(t *testing.T) {
	env := []string{"LOOTARR_AUTOMATION_TORRENTLIFECYCLE_INTERVAL=5m", "LOOTARR_AUTOMATION_TORRENTLIFECYCLE_COMPARERATE=1",
		"LOOTARR_AUTOMATION_TORRENTLIFECYCLE_EXPORTSPERRUN=1000",
		"LOOTARR_AUTOMATION_TORRENTLIFECYCLE_CLIENTS_QBIT_SEEDQUEUELIMIT=off"}
	l := mustLoad(t, inputs(nil, env, nil)).TorrentLifecycle
	if l.Interval != 5*time.Minute || l.CompareRate != 1 || l.ExportsPerRun != 1000 {
		t.Fatalf("values: %+v", l)
	}
	got := l.Effective("qbit")
	if !got.AutoRemove || !got.SeedQueueLimit.Off || !slices.Equal(got.KeepSeeding, []string{"lan", ShareCategory}) {
		t.Fatalf("entry with only a limit keeps the other defaults: %+v", got)
	}
}

func TestTorrentLifecycleShareCategoryIsAlwaysKept(t *testing.T) {
	l := TorrentLifecycle{Clients: map[domain.ObjectKey]ClientLifecycle{
		"a": {KeepSeeding: []string{"x"}},
		"b": {KeepSeeding: []string{ShareCategory, "x"}},
		"c": {},
	}}
	for client, want := range map[domain.ObjectKey][]string{
		"a": {"x", ShareCategory}, "b": {ShareCategory, "x"}, "c": {"lan", ShareCategory}, "none": {"lan", ShareCategory},
	} {
		if got := l.Effective(client).KeepSeeding; !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", client, got, want)
		}
	}
	got := l.Effective("a")
	got.KeepSeeding[0] = "changed"
	if l.Clients["a"].KeepSeeding[0] != "x" {
		t.Fatal("the effective list shares memory with the configuration")
	}
	if l.Effective("c").AutoRemove {
		t.Fatal("a configured entry keeps its own autoRemove")
	}
}

func TestTorrentLifecycleRejectsBadValuesNamingTheKey(t *testing.T) {
	const base = "automation.torrentLifecycle."
	long := strings.Repeat("a", 65)
	for _, tc := range []struct{ yml, key string }{
		{"interval: 4m59s", "interval"},
		{"interval: soon", "interval"},
		{"compareRate: 0", "compareRate"},
		{"compareRate: fast", "compareRate"},
		{"compareBudget: -1", "compareBudget"},
		{"exportsPerRun: -1", "exportsPerRun"},
		{"exportsPerRun: 1001", "exportsPerRun"},
		{"clients: { qbit: { seedQueueLimit: 59m59s } }", "clients.qbit.seedQueueLimit"},
		{"clients: { qbit: { seedQueueLimit: never } }", "clients.qbit.seedQueueLimit"},
		{"clients: { qbit: { keepSeeding: [a/b] } }", "clients.qbit.keepSeeding.0"},
		{"clients: { qbit: { keepSeeding: [ok, \"\"] } }", "clients.qbit.keepSeeding.1"},
		{"clients: { qbit: { keepSeeding: [" + long + "] } }", "clients.qbit.keepSeeding.0"},
	} {
		_, err := lifecycleLoad(t, lifecycleClient+"automation:\n  torrentLifecycle:\n    "+tc.yml+"\n")
		var errs Errors
		if !errors.As(err, &errs) || len(errs) != 1 || errs[0].Path != base+tc.key {
			t.Errorf("%s: %v", tc.yml, err)
		}
	}
}

func TestTorrentLifecycleAcceptsBoundaries(t *testing.T) {
	c, err := lifecycleLoad(t, lifecycleClient+`automation:
  torrentLifecycle:
    interval: 5m
    compareRate: 1
    exportsPerRun: 1000
    clients:
      qbit:
        keepSeeding: [`+strings.Repeat("a", 64)+`]
        seedQueueLimit: 1h
`)
	if err != nil {
		t.Fatal(err)
	}
	if got := c.TorrentLifecycle.Effective("qbit").SeedQueueLimit; got.Fixed != time.Hour {
		t.Fatalf("limit %+v", got)
	}
}

func TestTorrentLifecycleWarnsAboutUnknownClients(t *testing.T) {
	c, err := lifecycleLoad(t, lifecycleClient+`automation:
  torrentLifecycle:
    clients:
      qbit: { autoRemove: false }
      gone: { autoRemove: false }
`)
	if err != nil {
		t.Fatal(err)
	}
	var hits []string
	for _, w := range c.Warnings {
		if strings.Contains(w, "torrentLifecycle") {
			hits = append(hits, w)
		}
	}
	if len(hits) != 1 || !strings.HasPrefix(hits[0], "automation.torrentLifecycle.clients.gone (/c.yml:") ||
		!strings.Contains(hits[0], "download client") {
		t.Fatalf("warnings: %v", c.Warnings)
	}
}

func TestTorrentLifecycleIsLive(t *testing.T) {
	a, err := lifecycleLoad(t, lifecycleClient)
	if err != nil {
		t.Fatal(err)
	}
	b, err := lifecycleLoad(t, lifecycleClient+"automation:\n  torrentLifecycle:\n    interval: 20m\n")
	if err != nil {
		t.Fatal(err)
	}
	boot, live := Diff(a, b)
	if len(boot) != 0 || !slices.Equal(live, []string{"automation"}) {
		t.Fatalf("interval change: %v %v", boot, live)
	}
	rows := NewSchema(testRegistry(t)).Reference().Rows
	for key, def := range map[string]string{
		"interval": "15m0s", "compareRate": "64MiB", "compareBudget": "32GiB", "exportsPerRun": "100",
		"clients.<name>.autoRemove": "true", "clients.<name>.keepSeeding.<n>": "", "clients.<name>.seedQueueLimit": "client",
	} {
		row := rowByKey(t, rows, "automation.torrentLifecycle."+key)
		if !row.Live || strings.TrimSpace(row.Doc) == "" || row.Default != def {
			t.Errorf("%s: live=%v default=%q doc=%q", key, row.Live, row.Default, row.Doc)
		}
	}
}

func TestRedundantRemovalIsOnByDefaultAndSwitchable(t *testing.T) {
	if !mustLoad(t, inputs(nil, nil, nil)).TorrentLifecycle.Effective("qbit").RemoveRedundant {
		t.Fatal("a client without an entry removes repeats")
	}
	c, err := lifecycleLoad(t, lifecycleClient+`automation:
  torrentLifecycle:
    clients:
      qbit: { autoRemove: true }
      other: { removeRedundant: false }
`)
	if err != nil {
		t.Fatal(err)
	}
	l := c.TorrentLifecycle
	if !l.Effective("qbit").RemoveRedundant || l.Effective("other").RemoveRedundant || !l.Effective("other").AutoRemove {
		t.Fatalf("%+v", l.Clients)
	}
}

func TestSeedRules(t *testing.T) {
	c, err := lifecycleLoad(t, lifecycleClient+`automation:
  torrentLifecycle:
    seedRules:
      - { tracker: Tracker.Example.org, time: 72h }
      - { tracker: other.example, ratio: 1.5 }
      - { tracker: both.example, time: 1h, ratio: 0.5 }
`)
	if err != nil {
		t.Fatal(err)
	}
	want := []SeedRule{{Tracker: "tracker.example.org", Time: 72 * time.Hour}, {Tracker: "other.example", Ratio: 1.5},
		{Tracker: "both.example", Time: time.Hour, Ratio: 0.5}}
	if !slices.Equal(c.TorrentLifecycle.SeedRules, want) {
		t.Fatalf("%+v", c.TorrentLifecycle.SeedRules)
	}
	if got := mustLoad(t, inputs(nil, nil, nil)).TorrentLifecycle.SeedRules; len(got) != 0 {
		t.Fatalf("no rules by default: %v", got)
	}
	const base = "automation.torrentLifecycle.seedRules.0."
	for _, tc := range []struct{ yml, key string }{
		{"{ tracker: \"\" }", "tracker"},
		{"{ tracker: https://t.example }", "tracker"},
		{"{ tracker: t.example/announce }", "tracker"},
		{"{ tracker: t.example, ratio: -1 }", "ratio"},
		{"{ tracker: t.example, time: soon }", "time"},
	} {
		_, err := lifecycleLoad(t, lifecycleClient+"automation:\n  torrentLifecycle:\n    seedRules:\n      - "+tc.yml+"\n")
		var errs Errors
		if !errors.As(err, &errs) || len(errs) != 1 || errs[0].Path != base+tc.key {
			t.Errorf("%s: %v", tc.yml, err)
		}
	}
	rows := NewSchema(testRegistry(t)).Reference().Rows
	for _, key := range []string{"seedRules.<n>.tracker", "seedRules.<n>.time", "seedRules.<n>.ratio", "clients.<name>.removeRedundant"} {
		if row := rowByKey(t, rows, "automation.torrentLifecycle."+key); !row.Live || strings.TrimSpace(row.Doc) == "" {
			t.Errorf("%s: live=%v doc=%q", key, row.Live, row.Doc)
		}
	}
}

func TestParseSeedQueueLimit(t *testing.T) {
	for in, want := range map[string]SeedQueueLimit{
		"client": {}, "off": {Off: true}, "1h": {Fixed: time.Hour}, "48h": {Fixed: 48 * time.Hour},
	} {
		if got, err := ParseSeedQueueLimit(in); err != nil || got != want {
			t.Errorf("%q = %+v, %v; want %+v", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "59m59s", "0", "-2h", "sometimes"} {
		if _, err := ParseSeedQueueLimit(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestSeedQueueLimitStringAndResolve(t *testing.T) {
	const clientLimit = 72 * time.Hour
	for _, tc := range []struct {
		l    SeedQueueLimit
		text string
		want time.Duration
	}{
		{SeedQueueLimit{}, "client", clientLimit},
		{SeedQueueLimit{Off: true}, "off", 0},
		{SeedQueueLimit{Fixed: 48 * time.Hour}, "48h0m0s", 48 * time.Hour},
	} {
		if tc.l.String() != tc.text || tc.l.Resolve(clientLimit) != tc.want {
			t.Errorf("%+v: %q %v", tc.l, tc.l.String(), tc.l.Resolve(clientLimit))
		}
		if back, err := ParseSeedQueueLimit(tc.l.String()); err != nil || back != tc.l {
			t.Errorf("%+v does not read back: %+v %v", tc.l, back, err)
		}
	}
	if tiny := (SeedQueueLimit{Fixed: time.Nanosecond}); tiny.String() != "1ns" || tiny.Resolve(clientLimit) != time.Nanosecond {
		t.Errorf("any fixed limit is the limit: %q %v", tiny.String(), tiny.Resolve(clientLimit))
	}
}
