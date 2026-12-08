// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package providers

import "strings"

// prefixLen bounds the module part of a stored key.
const prefixLen = 16

// Prefix is the stored-key prefix of a module: its id with everything but
// lower-case letters and digits removed, cut to 16 characters, plus "x". It
// depends on the id only, so it is stable across module versions.
func Prefix(moduleID string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(moduleID) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	s := b.String()
	if len(s) > prefixLen {
		s = s[:prefixLen]
	}
	return s + "x"
}

// StoredKey is the key a declared object is stored under.
func StoredKey(moduleID, local string) string { return Prefix(moduleID) + local }

// LocalKey reverses StoredKey; false when key is not one of the module's.
func LocalKey(moduleID, key string) (string, bool) {
	local, ok := strings.CutPrefix(key, Prefix(moduleID))
	return local, ok && local != ""
}
