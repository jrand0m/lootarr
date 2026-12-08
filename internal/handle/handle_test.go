// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package handle

import (
	"bytes"
	"strings"
	"testing"
)

func TestNewDrawsFourSymbolsOfTheAlphabet(t *testing.T) {
	h, err := New(bytes.NewReader([]byte{0, 9, 30, 10}))
	if err != nil || h != "ak9m" {
		t.Fatalf("%q %v", h, err)
	}
	if Alphabet != "abcdefghjkmnpqrstuvwxyz23456789" || Len != 4 || strings.ContainsAny(Alphabet, "0o1li") {
		t.Fatal(Alphabet)
	}
	if _, err := New(bytes.NewReader(nil)); err == nil {
		t.Fatal("an empty source")
	}
}

func TestParseReadsATypedHandle(t *testing.T) {
	for in, want := range map[string]string{" #K7M2 ": "k7m2", "k7m2": "k7m2", "#zz99": "zz99", "abcd": "abcd"} {
		got, ok := Parse(in)
		if got != want || ok != (want != "") {
			t.Errorf("%q → %q %v", in, got, ok)
		}
	}
	for _, in := range []string{"k7m", "k7m22", "k0m2", "k1m2", "kim2", "klm2", "kom2", "##k7m2", "", "#", "k7 m2", "k7m-"} {
		if got, ok := Parse(in); ok || got != "" {
			t.Errorf("%q is not a handle: %q", in, got)
		}
	}
}
