// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package lifecycle_test

import (
	"reflect"
	"testing"

	"github.com/jrand0m/lootarr/internal/lifecycle"
)

const (
	hexHash = "c12fe1c06bba254a9dc9f519b335aa7c1367a88a"
	// b32Hash is hexHash in base32, as some clients write the btih.
	b32Hash = "YEX6DQDLXISUVHOJ6UM3GNNKPQJWPKEK"
)

func TestParseMagnet(t *testing.T) {
	for _, tc := range []struct {
		name string
		raw  string
		want lifecycle.Magnet
	}{
		{
			"hex hash, name and several trackers",
			"magnet:?xt=urn:btih:" + hexHash + "&dn=Show.S01E01.1080p&tr=udp%3A%2F%2Ft1.example%3A80%2Fannounce&tr=https%3A%2F%2Ft2.example%2Fabc%2Fannounce",
			lifecycle.Magnet{Hash: hexHash, Name: "Show.S01E01.1080p", Trackers: []string{"udp://t1.example:80/announce", "https://t2.example/abc/announce"}},
		},
		{
			"upper-case hex is lowered",
			"magnet:?xt=urn:btih:C12FE1C06BBA254A9DC9F519B335AA7C1367A88A",
			lifecycle.Magnet{Hash: hexHash},
		},
		{
			"base32 hash",
			"magnet:?xt=urn:btih:" + b32Hash + "&dn=x",
			lifecycle.Magnet{Hash: hexHash, Name: "x"},
		},
		{
			"lower-case base32 hash",
			"magnet:?xt=urn:btih:yex6dqdlxisuvhoj6um3gnnkpqjwpkek",
			lifecycle.Magnet{Hash: hexHash},
		},
		{
			"no trackers",
			"magnet:?dn=Name&xt=urn:btih:" + hexHash,
			lifecycle.Magnet{Hash: hexHash, Name: "Name"},
		},
		{
			"btih after another hash kind",
			"magnet:?xt=urn:btmh:1220abcd&xt=urn:btih:" + hexHash,
			lifecycle.Magnet{Hash: hexHash},
		},
		{
			"upper-case scheme and urn",
			"MAGNET:?xt=URN:BTIH:" + hexHash,
			lifecycle.Magnet{Hash: hexHash},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := lifecycle.ParseMagnet(tc.raw)
			if err != nil {
				t.Fatalf("ParseMagnet: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("ParseMagnet = %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestParseMagnetRejects(t *testing.T) {
	for _, tc := range []struct{ name, raw string }{
		{"not a magnet", "https://example.org/file.torrent"},
		{"empty", ""},
		{"magnet without query", "magnet:xt=urn:btih:" + hexHash},
		{"no btih", "magnet:?dn=Name&tr=udp%3A%2F%2Ft1.example"},
		{"other hash kind only", "magnet:?xt=urn:btmh:1220abcd"},
		{"bad escape", "magnet:?xt=urn:btih:" + hexHash + "&dn=%zz"},
		{"hash too short", "magnet:?xt=urn:btih:" + hexHash[:39]},
		{"hash too long", "magnet:?xt=urn:btih:" + hexHash + "0"},
		{"not hex", "magnet:?xt=urn:btih:" + "g" + hexHash[1:]},
		{"not base32", "magnet:?xt=urn:btih:" + "1" + b32Hash[1:]},
		{"prefix only", "magnet:?xt=urn:btih"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got, err := lifecycle.ParseMagnet(tc.raw); err == nil {
				t.Fatalf("ParseMagnet(%q) = %#v, want an error", tc.raw, got)
			}
		})
	}
}

func TestOrigins(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   []string
		want []string
	}{
		{"nil", nil, []string{}},
		{"passkey in path dropped", []string{"https://tracker.example/abcdef0123/announce"}, []string{"https://tracker.example"}},
		{"passkey in query dropped, port kept", []string{"http://tracker.example:2710/announce?passkey=secret"}, []string{"http://tracker.example:2710"}},
		{"user info dropped", []string{"udp://user:pass@tracker.example:80"}, []string{"udp://tracker.example:80"}},
		{"host lowered", []string{"udp://Tracker.Example:80/announce"}, []string{"udp://tracker.example:80"}},
		{"unparsable skipped", []string{"http://[::1/announce", "udp://ok.example:1"}, []string{"udp://ok.example:1"}},
		{"host-less skipped", []string{"not a url", "file:///etc/passwd"}, []string{}},
		{"scheme-less skipped", []string{"//tracker.example/announce"}, []string{}},
		{"empty skipped", []string{""}, []string{}},
		{
			"duplicates removed, order kept",
			[]string{"udp://b.example:1/a", "udp://a.example:1", "udp://b.example:1/other", "https://b.example:1"},
			[]string{"udp://b.example:1", "udp://a.example:1", "https://b.example:1"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := lifecycle.Origins(tc.in); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("Origins = %#v, want %#v", got, tc.want)
			}
		})
	}
}
