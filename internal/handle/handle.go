// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package handle is the short code that names one of lootarr's downloads
// in chat messages while it is in its client, such as k7m2.
package handle

import (
	"io"
	"strings"

	"github.com/jrand0m/lootarr/internal/randcode"
)

// Alphabet is lower-case letters and digits without the ones read alike
// (0/o, 1/l/i).
const Alphabet = "abcdefghjkmnpqrstuvwxyz23456789"

// Len is a handle's length.
const Len = 4

// New draws a handle from r.
func New(r io.Reader) (string, error) { return randcode.Draw(r, Alphabet, Len) }

// Parse reads a typed handle: spaces around it, one leading # and case do
// not matter.
func Parse(s string) (string, bool) {
	h := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(s), "#"))
	if len(h) != Len || strings.Trim(h, Alphabet) != "" {
		return "", false
	}
	return h, true
}
