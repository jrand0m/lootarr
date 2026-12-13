// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package affix attaches a fixed tail to a value that may be absent.
package affix

// Suffix is s followed by tail, or "" when s is empty: an unset address gets
// no path, the top of a root gets no separator.
func Suffix(s, tail string) string {
	if s == "" {
		return ""
	}
	return s + tail
}
