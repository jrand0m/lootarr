// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"io"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/randcode"
)

// Pairing rules.
const (
	codeAlphabet       = "ABCDEFGHJKMNPQRSTUVWXYZ23456789" // no 0/O, 1/I/L
	codeLen            = 8
	pairingTTL         = 10 * time.Minute
	maxPairingFailures = 5
)

// newCode draws a pairing code, shown as ABCD-EFGH.
func newCode(r io.Reader) (string, error) {
	c, err := randcode.Draw(r, codeAlphabet, codeLen)
	if err != nil {
		return "", err
	}
	return c[:codeLen/2] + "-" + c[codeLen/2:], nil
}

// normalizeCode reads a typed code: case, dashes and spaces do not matter.
func normalizeCode(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '-' || r == ' ' {
			return -1
		}
		return r
	}, strings.ToUpper(strings.TrimSpace(s)))
}

// codeHash is what is stored for a code.
func codeHash(code string) string {
	sum := sha256.Sum256([]byte(normalizeCode(code)))
	return hex.EncodeToString(sum[:])
}

// sameHash compares two hashes in constant time.
func sameHash(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

var randReader io.Reader = rand.Reader
