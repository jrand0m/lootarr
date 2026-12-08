// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package randcode

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

const alphabet = "abcdefghjkmnpqrstuvwxyz23456789" // 31 symbols: bytes from 248 on are skipped

func TestDrawSkipsTheBiasedTopOfTheByteRange(t *testing.T) {
	src := bytes.NewReader([]byte{248, 0, 255, 30, 31, 1, 2, 3})
	got, err := Draw(src, alphabet, 4)
	if err != nil || got != "a9ab" {
		t.Fatalf("%q %v", got, err)
	}
	if got, _ := Draw(bytes.NewReader([]byte{247, 62, 0, 1}), alphabet, 2); got != "9a" {
		t.Fatalf("247 is the last byte kept: %q", got)
	}
	for range 50 {
		c, err := Draw(bytes.NewReader(bytes.Repeat([]byte{7, 200, 251}, 10)), alphabet, 6)
		if err != nil || len(c) != 6 || strings.Trim(c, alphabet) != "" {
			t.Fatalf("%q %v", c, err)
		}
	}
}

type failing struct{}

var errBroken = errors.New("broken")

func (failing) Read([]byte) (int, error) { return 0, errBroken }

func TestDrawReturnsTheReadersError(t *testing.T) {
	if _, err := Draw(failing{}, alphabet, 4); !errors.Is(err, errBroken) {
		t.Fatal(err)
	}
	if _, err := Draw(bytes.NewReader([]byte{250, 251, 252, 253}), alphabet, 4); err == nil {
		t.Fatal("a source that runs out before the code is drawn")
	}
}
