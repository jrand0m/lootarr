// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package lifecycle_test

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/lifecycle"
)

// d is a bencode dictionary for the test fixtures.
type d map[string]any

// l is a bencode list for the test fixtures.
type l []any

// benc encodes a fixture: int and int64 as integers, string as byte
// strings, l as lists and d as dictionaries with sorted keys.
func benc(v any) string {
	switch v := v.(type) {
	case int:
		return fmt.Sprintf("i%de", v)
	case string:
		return fmt.Sprintf("%d:%s", len(v), v)
	case l:
		var b strings.Builder
		for _, x := range v {
			b.WriteString(benc(x))
		}
		return "l" + b.String() + "e"
	case d:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		var b strings.Builder
		for _, k := range keys {
			b.WriteString(benc(k) + benc(v[k]))
		}
		return "d" + b.String() + "e"
	}
	panic(fmt.Sprintf("benc: %T", v))
}

func singleFile() d {
	return d{
		"announce": "https://t1.example/pk/announce",
		"info":     d{"name": "Movie.2020.mkv", "length": 1234, "piece length": 16384, "pieces": "xxxxxxxxxxxxxxxxxxxx"},
	}
}

func multiFile() d {
	return d{
		"announce": "udp://t1.example:80",
		"announce-list": l{
			l{"udp://t1.example:80", "udp://t2.example:80"},
			l{"https://t3.example/announce", "udp://t2.example:80"},
		},
		"info": d{
			"name":    "Show.S01",
			"private": 1,
			"files": l{
				d{"length": 100, "path": l{"Show.S01E01.mkv"}},
				d{"length": 7, "path": l{"Extras", "sample.mkv"}},
			},
		},
	}
}

func TestParseMetainfo(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   d
		want lifecycle.Metainfo
	}{
		{
			"single file",
			singleFile(),
			lifecycle.Metainfo{
				Name:     "Movie.2020.mkv",
				Files:    []lifecycle.File{{Path: "Movie.2020.mkv", Size: 1234}},
				Trackers: []string{"https://t1.example/pk/announce"},
			},
		},
		{
			"multi file with root folder, merged trackers, private",
			multiFile(),
			lifecycle.Metainfo{
				Name: "Show.S01",
				Files: []lifecycle.File{
					{Path: "Show.S01/Show.S01E01.mkv", Size: 100},
					{Path: "Show.S01/Extras/sample.mkv", Size: 7},
				},
				Trackers: []string{"udp://t1.example:80", "udp://t2.example:80", "https://t3.example/announce"},
				Private:  true,
			},
		},
		{
			"no trackers, private other than 1, empty file",
			d{"info": d{"name": "a.bin", "length": 0, "private": 0}},
			lifecycle.Metainfo{Name: "a.bin", Files: []lifecycle.File{{Path: "a.bin", Size: 0}}, Trackers: []string{}},
		},
		{
			"malformed tracker entries ignored",
			d{
				"announce":      7,
				"announce-list": l{"udp://flat.example", l{7, "", "udp://ok.example"}},
				"info":          d{"name": "a.bin", "length": 1},
			},
			lifecycle.Metainfo{Name: "a.bin", Files: []lifecycle.File{{Path: "a.bin", Size: 1}}, Trackers: []string{"udp://ok.example"}},
		},
		{
			"announce-list not a list",
			d{"announce-list": "udp://x.example", "info": d{"name": "a.bin", "length": 1}},
			lifecycle.Metainfo{Name: "a.bin", Files: []lifecycle.File{{Path: "a.bin", Size: 1}}, Trackers: []string{}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := lifecycle.ParseMetainfo([]byte(benc(tc.in)))
			if err != nil {
				t.Fatalf("ParseMetainfo: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("ParseMetainfo = %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestParseMetainfoRejects(t *testing.T) {
	withInfo := func(info d) string { return benc(d{"info": info}) }
	withFiles := func(files ...any) string { return withInfo(d{"name": "root", "files": l(files)}) }
	for _, tc := range []struct{ name, raw string }{
		{"not bencode", "not a torrent"},
		{"empty", ""},
		{"truncated", benc(singleFile())[:20]},
		{"top level not a dictionary", benc(l{"x"})},
		{"missing info", benc(d{"announce": "udp://x.example"})},
		{"info not a dictionary", benc(d{"info": "x"})},
		{"missing name", withInfo(d{"length": 1})},
		{"name not a string", withInfo(d{"name": 1, "length": 1})},
		{"empty name", withInfo(d{"name": "", "length": 1})},
		{"name is dot-dot", withInfo(d{"name": "..", "length": 1})},
		{"name is dot", withInfo(d{"name": ".", "length": 1})},
		{"name with a slash", withInfo(d{"name": "../etc/passwd", "length": 1})},
		{"name with a backslash", withInfo(d{"name": `..\x`, "length": 1})},
		{"name with a NUL", withInfo(d{"name": "a\x00b", "length": 1})},
		{"single file without length", withInfo(d{"name": "a.bin"})},
		{"single file with negative length", withInfo(d{"name": "a.bin", "length": -1})},
		{"files not a list", withInfo(d{"name": "root", "files": "x"})},
		{"file not a dictionary", withFiles("x")},
		{"file without length", withFiles(d{"path": l{"a"}})},
		{"file with negative length", withFiles(d{"length": -1, "path": l{"a"}})},
		{"file without path", withFiles(d{"length": 1})},
		{"file path not a list", withFiles(d{"length": 1, "path": "a"})},
		{"file path empty", withFiles(d{"length": 1, "path": l{}})},
		{"file path element not a string", withFiles(d{"length": 1, "path": l{1}})},
		{"file path escapes", withFiles(d{"length": 1, "path": l{"..", "..", "etc", "passwd"}})},
		{"file path element with a slash", withFiles(d{"length": 1, "path": l{"a/../../b"}})},
		{"file path element empty", withFiles(d{"length": 1, "path": l{"a", ""}})},
		{"second file bad", withFiles(d{"length": 1, "path": l{"a"}}, d{"length": 1, "path": l{".."}})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got, err := lifecycle.ParseMetainfo([]byte(tc.raw)); err == nil {
				t.Fatalf("ParseMetainfo = %#v, want an error", got)
			}
		})
	}
}
