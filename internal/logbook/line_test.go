// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package logbook

import (
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestLevelOfMapsEverySlogLevel(t *testing.T) {
	cases := map[slog.Level]Level{slog.LevelDebug - 4: Debug, slog.LevelDebug: Debug, slog.LevelInfo - 1: Debug, slog.LevelInfo: Info,
		slog.LevelWarn - 1: Info, slog.LevelWarn: Warn, slog.LevelWarn + 1: Error, slog.LevelError: Error, slog.LevelError + 8: Error}
	for in, want := range cases {
		if got := LevelOf(in); got != want {
			t.Errorf("%d → %s, want %s", in, got, want)
		}
	}
	for _, s := range []string{"debug", "info", "warn", "error"} {
		l, ok := ParseLevel(s)
		if !ok || l.String() != s {
			t.Errorf("%s: %s %v", s, l, ok)
		}
	}
	for _, s := range []string{"", "WARN", "fatal"} {
		if _, ok := ParseLevel(s); ok {
			t.Errorf("%q parsed", s)
		}
	}
}

func line(level Level, module, msg string, fields ...Field) *Line {
	return &Line{Seq: 1, At: time.Date(2026, 12, 8, 3, 15, 0, 123e6, time.UTC), Level: level, Module: module, Message: msg, Fields: fields}
}

func TestFilterMatch(t *testing.T) {
	l := line(Warn, "queue", "Download client unreachable", Field{"client", "qBit"}, Field{"tries", int64(3)})
	cases := []struct {
		f    Filter
		want bool
	}{
		{Filter{}, true},
		{Filter{MinLevel: Warn}, true},
		{Filter{MinLevel: Error}, false},
		{Filter{Module: "queue"}, true},
		{Filter{Module: "que"}, false},
		{Filter{Text: "UNREACHABLE"}, true},
		{Filter{Text: "QUEUE"}, true},
		{Filter{Text: "client=qbit"}, true},
		{Filter{Text: "tries=3"}, true},
		{Filter{Text: "tries=4"}, false},
		{Filter{Text: "nothing"}, false},
		{Filter{MinLevel: Debug, Module: "queue", Text: "qbit"}, true},
	}
	for _, c := range cases {
		if got := c.f.Match(l); got != c.want {
			t.Errorf("%+v → %v", c.f, got)
		}
	}
}

func TestCostFollowsTheFormula(t *testing.T) {
	l := line(Info, "queue", "hello", Field{"a", "xyz"}, Field{"n", int64(-120)}, Field{"ok", true}, Field{"f", 1.5})
	want := 5 + 5 + (1 + 3) + (1 + 4) + (2 + 4) + (1 + 3) + 96 + 32*4
	if got := Cost(l); got != want {
		t.Fatalf("cost %d want %d", got, want)
	}
	if got := Cost(line(Info, "", "")); got != 96 {
		t.Fatalf("empty cost %d", got)
	}
}

func TestTruncateShortensLongLinesOnly(t *testing.T) {
	msg, fields, cut := Truncate("short", []Field{{"k", "v"}})
	if cut || msg != "short" || fields[0].Value != "v" {
		t.Fatal("short line changed")
	}
	big := strings.Repeat("é", 50<<10) // 100 KiB
	in := []Field{{"body", strings.Repeat("x", 30<<10)}, {"n", int64(1)}, {"tiny", "ab"}}
	msg, fields, cut = Truncate(big, in)
	if !cut || !strings.HasSuffix(msg, TruncMark) || !strings.HasSuffix(fields[0].Value.(string), TruncMark) {
		t.Fatalf("not truncated: %v", cut)
	}
	if fields[2].Value != "ab" || fields[1].Value != int64(1) || in[0].Value.(string)[0] != 'x' || len(in[0].Value.(string)) != 30<<10 {
		t.Fatal("short values or the caller's fields changed")
	}
	if !strings.HasPrefix(msg, "é") || strings.ContainsRune(msg, '�') {
		t.Fatal("cut inside a character")
	}
	if total := lineSize(msg, fields); total > MaxLineBytes || total < MaxLineBytes-64 {
		t.Fatalf("total %d", total)
	}
	exact := strings.Repeat("y", MaxLineBytes)
	if m, _, cut := Truncate(exact, nil); cut || m != exact {
		t.Fatal("a line of exactly the cap was cut")
	}
	if m, _, cut := Truncate(exact+"y", nil); !cut || len(m) > MaxLineBytes {
		t.Fatalf("one byte over: %d", len(m))
	}
}

func TestModuleOfNamesThePackage(t *testing.T) {
	cases := map[string]string{
		"github.com/jrand0m/lootarr/internal/queue.(*Queue).poll":              "queue",
		"github.com/jrand0m/lootarr/internal/plugins/qbittorrent.list":         "qbittorrent",
		"main.(*kernel).registerJobs.func1":                                    "server",
		"github.com/jrand0m/lootarr/internal/store.Progress.backupLogged":      "store",
		"github.com/jrand0m/lootarr/internal/queue.run[...].func2":             "queue",
		"github.com/jrand0m/lootarr/internal/fold.Map[github.com/x/y.T].func1": "fold",
		"github.com/jrand0m/lootarr/internal/importer.(*Importer).Run.func3.1": "importer",
		"":          "server",
		"main.main": "server",
		"github.com/jrand0m/lootarr/cmd/lootarr.cli.serve": "server",
	}
	for in, want := range cases {
		if got := ModuleOf(in); got != want {
			t.Errorf("%q → %q want %q", in, got, want)
		}
	}
}

type stringer struct{}

func (stringer) String() string { return "S" }

func TestFieldsFlattenGroupsAndTypeValues(t *testing.T) {
	when := time.Date(2026, 1, 2, 3, 4, 5, 0, time.FixedZone("x", 3600))
	attrs := []slog.Attr{slog.String("s", "v"), slog.Int("i", 7), slog.Uint64("u", 8), slog.Float64("f", 0.5), slog.Bool("b", true),
		slog.Duration("d", 1500*time.Millisecond), slog.Time("t", when), slog.Any("err", errors.New("boom")), slog.Any("x", stringer{}),
		slog.Group("g", slog.String("k", "v"), slog.Group("h", slog.Int("n", 1))), slog.Group("", slog.String("inline", "y")), {},
		slog.Uint64("big", 1<<63)}
	got := AppendFields(nil, "pre", attrs)
	want := []Field{{"pre.s", "v"}, {"pre.i", int64(7)}, {"pre.u", int64(8)}, {"pre.f", 0.5}, {"pre.b", true}, {"pre.d", "1.5s"},
		{"pre.t", "2026-01-02T02:04:05Z"}, {"pre.err", "boom"}, {"pre.x", "S"}, {"pre.g.k", "v"}, {"pre.g.h.n", int64(1)}, {"pre.inline", "y"},
		{"pre.big", "9223372036854775808"}}
	if len(got) != len(want) {
		t.Fatalf("%v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d: %#v want %#v", i, got[i], want[i])
		}
	}
	if f := AppendFields(nil, "", []slog.Attr{slog.Int("a", 1)}); f[0].Key != "a" {
		t.Fatal("no prefix")
	}
}

func TestLineJSON(t *testing.T) {
	l := line(Warn, "queue", "say \"hi\"", Field{"z", "1"}, Field{"a", int64(2)}, Field{"ok", false}, Field{"f", 0.25})
	got := string(l.AppendJSON(nil))
	want := `{"seq":1,"at":"2026-12-08T03:15:00.123Z","level":"warn","module":"queue","message":"say \"hi\"","fields":{"z":"1","a":2,"ok":false,"f":0.25}}`
	if got != want {
		t.Fatalf("\n got %s\nwant %s", got, want)
	}
	l.Truncated, l.Fields = true, nil
	if got := string(l.AppendJSON(nil)); !strings.HasSuffix(got, `"fields":{},"truncated":true}`) {
		t.Fatal(got)
	}
}

func TestStringsEncodeAsValidJSON(t *testing.T) {
	cases := map[string]string{
		"plain":       `"plain"`,
		"q\"b\\":      `"q\"b\\"`,
		"a\nb\rc\td":  `"a\nb\rc\td"`,
		"\x01\x1f":    `"\u0001\u001f"`,
		"é😀":          `"é😀"`,
		"bad\xffbyte": `"bad\ufffdbyte"`,
		"sep  .":      `"sep\u2028\u2029."`,
		" ~\x7f":      "\" ~\x7f\"",
	}
	for in, want := range cases {
		got := string(appendString(nil, in))
		if got != want {
			t.Errorf("%q → %s want %s", in, got, want)
		}
		var back string
		if err := json.Unmarshal([]byte(got), &back); err != nil {
			t.Errorf("%q: %v", in, err)
		}
	}
}
