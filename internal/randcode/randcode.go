// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package randcode draws short random codes from an alphabet.
package randcode

import "io"

// Draw draws n symbols of alphabet (at most 256 symbols) from r. Bytes at
// the top of the range that would favour the first symbols are skipped, so
// every symbol is equally likely.
func Draw(r io.Reader, alphabet string, n int) (string, error) {
	limit := 256 - 256%len(alphabet)
	buf := make([]byte, n)
	out := make([]byte, 0, n)
	for len(out) < n {
		if _, err := io.ReadFull(r, buf); err != nil {
			return "", err
		}
		for _, b := range buf {
			if int(b) < limit && len(out) < n {
				out = append(out, alphabet[int(b)%len(alphabet)])
			}
		}
	}
	return string(out), nil
}
