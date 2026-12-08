// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package crdt

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
)

const (
	hexHash = "0123456789abcdef0123456789abcdef01234567"
	b32Hash = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"
	tracker = "udp://tracker.example.org:1337/announce"
)

func listed(def string) []string {
	if def == "publictracker" {
		return []string{tracker, "https://other.example.net/announce"}
	}
	return nil
}

func publicHint(t *testing.T) Hint {
	t.Helper()
	m, err := BuildMagnet(hexHash, "Artist - Album (2021) [FLAC]", []string{tracker})
	if err != nil {
		t.Fatal(err)
	}
	return Hint{Title: "Artist - Album (2021) [FLAC]", Protocol: domain.ProtoTorrent, Size: 312_000_000, Quality: "flac",
		InfoHash: hexHash, GUIDHash: HashGUID("https://tracker.example.org/details?id=1&passkey=secret"),
		IndexerDef: "publictracker", Public: true, Magnet: m}
}

func encode(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestParseHintKeepsEveryField(t *testing.T) {
	h := publicHint(t)
	got, err := ParseHint(encode(t, h), listed)
	if err != nil || got != h {
		t.Fatalf("ParseHint = %+v, %v", got, err)
	}
	private := Hint{Title: "Show S01E02 1080p WEB", Protocol: domain.ProtoUsenet, Size: 1, Quality: "web-1080p",
		IndexerDef: "newznab@indexer.example.com"}
	if got, err := ParseHint(encode(t, private), listed); err != nil || got != private {
		t.Fatalf("ParseHint(private) = %+v, %v", got, err)
	}
}

func TestHashGUIDIsHexSHA256(t *testing.T) {
	if got := HashGUID("abc"); got != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatalf("HashGUID = %s", got)
	}
}

func TestBuildMagnet(t *testing.T) {
	m, err := BuildMagnet(strings.ToUpper(hexHash), "A & B", []string{tracker})
	want := "magnet:?xt=urn:btih:" + hexHash + "&dn=A+%26+B&tr=udp%3A%2F%2Ftracker.example.org%3A1337%2Fannounce"
	if err != nil || m != want {
		t.Fatalf("BuildMagnet = %q, %v", m, err)
	}
	m, err = BuildMagnet(strings.ToLower(b32Hash), "x", nil)
	if err != nil || m != "magnet:?xt=urn:btih:"+b32Hash+"&dn=x" {
		t.Fatalf("BuildMagnet(base32) = %q, %v", m, err)
	}
	if _, err := BuildMagnet("abc", "x", nil); err == nil {
		t.Fatal("BuildMagnet accepted a short hash")
	}
}

func TestNormalInfoHash(t *testing.T) {
	cases := map[string]string{
		strings.ToUpper(hexHash): hexHash,
		hexHash:                  hexHash,
		strings.ToLower(b32Hash): b32Hash,
		"":                       "",
		"xyz":                    "",
		hexHash + "0":            "",
		strings.Repeat("1", 32):  "",
	}
	for in, want := range cases {
		got, ok := NormalInfoHash(in)
		if got != want || ok != (want != "") {
			t.Errorf("NormalInfoHash(%q) = %q, %v", in, got, ok)
		}
	}
}

func TestParseHintRejects(t *testing.T) {
	cases := map[string]func(h *Hint){
		"magnet on a private hint": func(h *Hint) { h.Public = false },
		"magnet on usenet":         func(h *Hint) { h.Protocol = domain.ProtoUsenet },
		"magnet without a hash":    func(h *Hint) { h.InfoHash = "" },
		"magnet for another hash":  func(h *Hint) { h.InfoHash = strings.Repeat("f", 40) },
		"magnet for another title": func(h *Hint) { h.Title = "Other" },
		"unlisted tracker":         func(h *Hint) { h.Magnet, _ = BuildMagnet(hexHash, h.Title, []string{"udp://evil.example/announce"}) },
		"tracker with a passkey":   func(h *Hint) { h.Magnet += "&tr=https%3A%2F%2Fprivate.example%2Fannounce%3Fpasskey%3Dx" },
		"extra magnet parameter":   func(h *Hint) { h.Magnet += "&xs=https%3A%2F%2Fexample.org%2Ff.torrent" },
		"http url as magnet":       func(h *Hint) { h.Magnet = "https://tracker.example.org/download/1.torrent" },
		"url in the title":         func(h *Hint) { h.Title, h.Magnet = "see https://x.example/dl?id=1", "" },
		"passkey in the title":     func(h *Hint) { h.Title, h.Magnet = "Album passkey=abcdef", "" },
		"apikey in the title":      func(h *Hint) { h.Title, h.Magnet = "Album apikey=abcdef", "" },
		"api_key in the title":     func(h *Hint) { h.Title, h.Magnet = "Album API_KEY = abcdef", "" },
		"cookie in the title":      func(h *Hint) { h.Title, h.Magnet = "uid=1; cookie=abc", "" },
		"torrent body as title":    func(h *Hint) { h.Title, h.Magnet = "d8:announce35:udp://tracker", "" },
		"nzb body as title":        func(h *Hint) { h.Title, h.Magnet = `<?xml version="1.0"?><nzb>`, "" },
		"control characters":       func(h *Hint) { h.Title, h.Magnet = "a\nb", "" },
		"empty title":              func(h *Hint) { h.Title, h.Magnet = "", "" },
		"very long title":          func(h *Hint) { h.Title, h.Magnet = strings.Repeat("a", 301), "" },
		"url as indexer":           func(h *Hint) { h.IndexerDef = "https://indexer.example.com/api?apikey=x" },
		"uppercase indexer":        func(h *Hint) { h.IndexerDef = "Tracker" },
		"bad guid hash":            func(h *Hint) { h.GUIDHash = "https://tracker.example.org/details?id=1" },
		"bad info hash":            func(h *Hint) { h.InfoHash, h.Magnet = "xyz", "" },
		"upper-case hex hash":      func(h *Hint) { h.InfoHash, h.Magnet = strings.ToUpper(hexHash), "" },
		"bad quality":              func(h *Hint) { h.Quality = "FLAC 24/96" },
		"negative size":            func(h *Hint) { h.Size = -1 },
		"source protocol":          func(h *Hint) { h.Protocol, h.Magnet = domain.ProtoSource, "" },
		"no protocol":              func(h *Hint) { h.Protocol, h.Magnet = "", "" },
	}
	for name, mutate := range cases {
		h := publicHint(t)
		mutate(&h)
		if got, err := ParseHint(encode(t, h), listed); err == nil {
			t.Errorf("%s: ParseHint accepted %+v", name, got)
		}
	}
}

func TestParseHintRejectsUnknownFieldsAndBadJSON(t *testing.T) {
	for _, raw := range []string{
		`{"title":"x","protocol":"torrent","size":1,"quality":"flac","indexerDef":"t","guid":"https://x/?passkey=1"}`,
		`{"title":"x","protocol":"torrent","size":1,"quality":"flac","indexerDef":"t","downloadUrl":"https://x/1.torrent"}`,
		`{"title":"x"`,
		`[]`,
	} {
		if h, err := ParseHint(json.RawMessage(raw), listed); err == nil {
			t.Errorf("ParseHint(%s) = %+v", raw, h)
		}
	}
}

func TestParseHintWithoutTrackerListAcceptsOnlyTrackerlessMagnets(t *testing.T) {
	h := publicHint(t)
	if _, err := ParseHint(encode(t, h), nil); err == nil {
		t.Fatal("accepted a tracker without a list")
	}
	h.Magnet, _ = BuildMagnet(hexHash, h.Title, nil)
	if _, err := ParseHint(encode(t, h), nil); err != nil {
		t.Fatalf("rejected a trackerless magnet: %v", err)
	}
}

func TestParseHintKey(t *testing.T) {
	for _, ok := range [][2]string{{"", "bluray-1080p"}, {"S01E02", "web-720p"}, {"S01", "flac"}, {"S2024E101", "flac"}, {artistMBID, "flac-24"}} {
		k, err := ParseHintKey(ok[0], ok[1])
		if err != nil || k != (HintKey{Unit: ok[0], Quality: ok[1]}) {
			t.Errorf("ParseHintKey(%q, %q) = %v, %v", ok[0], ok[1], k, err)
		}
	}
	for _, bad := range [][2]string{{"s01e02", "flac"}, {"S1E2", "flac"}, {"E02", "flac"}, {"x", "flac"}, {"", ""}, {"", "FLAC"}, {"", "a b"}} {
		if k, err := ParseHintKey(bad[0], bad[1]); err == nil {
			t.Errorf("ParseHintKey(%q, %q) = %v", bad[0], bad[1], k)
		}
	}
}
