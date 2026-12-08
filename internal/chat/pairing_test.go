// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestNewCodeIsGroupedAndUsesTheAlphabetOnly(t *testing.T) {
	// 250 is rejected (bias), the rest map onto the alphabet in order.
	src := bytes.NewReader(append([]byte{250, 0, 1, 2, 3, 4, 5, 6, 7}, make([]byte, 16)...))
	code, err := newCode(src)
	if err != nil || code != "ABCD-EFGH" {
		t.Fatalf("%q %v", code, err)
	}
	for i := 0; i < 50; i++ {
		c, _ := newCode(randReader)
		if len(c) != 9 || c[4] != '-' || strings.Trim(strings.ReplaceAll(c, "-", ""), codeAlphabet) != "" {
			t.Fatalf("bad code %q", c)
		}
	}
	if _, err := newCode(bytes.NewReader(nil)); err == nil {
		t.Fatal("empty source")
	}
	if _, err := newCode(failing{}); !errors.Is(err, errBroken) {
		t.Fatal(err)
	}
}

type failing struct{}

var errBroken = errors.New("broken")

func (failing) Read([]byte) (int, error) { return 0, errBroken }

func TestCodesCompareWhateverTheTyping(t *testing.T) {
	if normalizeCode(" abcd-efgh ") != "ABCDEFGH" || normalizeCode("AB CD EF GH") != "ABCDEFGH" {
		t.Fatal(normalizeCode(" abcd-efgh "))
	}
	if !sameHash(codeHash("abcd efgh"), codeHash("ABCD-EFGH")) || sameHash(codeHash("ABCD-EFGJ"), codeHash("ABCD-EFGH")) {
		t.Fatal("hash")
	}
}
