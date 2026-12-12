// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package bencode

import (
	"reflect"
	"strings"
	"testing"
)

func TestDecodeValues(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want any
	}{
		{"i42e", int64(42)},
		{"i-7e", int64(-7)},
		{"0:", ""},
		{"4:spam", "spam"},
		{"9:abcdefghi", "abcdefghi"},
		{"le", []any{}},
		{"li1e3:abce", []any{int64(1), "abc"}},
		{"de", map[string]any{}},
		{"d1:ai1e1:bl1:xee", map[string]any{"a": int64(1), "b": []any{"x"}}},
		{"i1etrailing", int64(1)},
		{"4:a:bc", "a:bc"},
	} {
		got, err := Decode([]byte(tc.in))
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("decode(%q) = %#v, %v; want %#v", tc.in, got, err, tc.want)
		}
	}
}

func TestDecodeRejectsMalformedInput(t *testing.T) {
	for _, in := range []string{
		"",
		"x",
		"-1:a",
		"i12",
		"ie",
		"iabce",
		"5:ab",
		"3x:abc",
		"99999999999999999999:a",
		"l",
		"li1e",
		"d",
		"d1:a",
		"di1ei2ee",
		"d1:ai1e",
	} {
		if got, err := Decode([]byte(in)); err == nil {
			t.Errorf("decode(%q) = %#v, want an error", in, got)
		}
	}
}

func TestDecodeLimitsNesting(t *testing.T) {
	for name, open := range map[string]string{"list": "l", "dict": "d1:k"} {
		nested := func(n int) []byte {
			return []byte(strings.Repeat(open, n) + "i1e" + strings.Repeat("e", n))
		}
		if _, err := Decode(nested(maxDepth)); err != nil {
			t.Errorf("%s nested %d deep: %v", name, maxDepth, err)
		}
		if _, err := Decode(nested(maxDepth + 1)); err == nil {
			t.Errorf("%s nested %d deep accepted", name, maxDepth+1)
		}
	}
}

func TestDecodeNestedDictionaries(t *testing.T) {
	got, err := Decode([]byte("d4:infod5:filesld6:lengthi3e4:pathl1:a1:beee4:name1:xeee"))
	want := map[string]any{"info": map[string]any{
		"files": []any{map[string]any{"length": int64(3), "path": []any{"a", "b"}}},
		"name":  "x",
	}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("Decode = %#v, %v; want %#v", got, err, want)
	}
}

func TestDecodeKeepsBinaryStrings(t *testing.T) {
	raw := []byte{0xff, 0x00, 0xfe, 'a'}
	got, err := Decode(append([]byte("4:"), raw...))
	if err != nil || got != string(raw) {
		t.Fatalf("Decode = %q, %v; want the four bytes unchanged", got, err)
	}
}

func TestDecodeRejectsTruncatedTorrent(t *testing.T) {
	full := "d4:infod6:lengthi3e4:name1:xee"
	for n := range len(full) {
		if _, err := Decode([]byte(full[:n])); err == nil {
			t.Errorf("Decode(%q) accepted a truncated value", full[:n])
		}
	}
}
