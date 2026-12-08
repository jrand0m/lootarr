// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package scrape

import (
	"errors"
	"testing"
)

func TestCheckReply(t *testing.T) {
	const tx = 7
	scrape := append(header(actionScrape, tx), make([]byte, 12)...)
	for _, tc := range []struct {
		name    string
		reply   []byte
		tracker bool // a tracker error rather than an unexpected reply
	}{
		{"bare error", header(actionError, tx), true},
		{"error with message", append(header(actionError, tx), "busy"...), true},
		{"too short for a header", header(actionScrape, tx)[:7], false},
		{"other transaction", append(header(actionScrape, tx+1), scrape[8:]...), false},
		{"other action", append(header(actionConnect, tx), scrape[8:]...), false},
		{"too short for the hashes", scrape[:19], false},
	} {
		_, err := checkReply(tc.reply, tx, actionScrape, 20)
		if err == nil || errors.Is(err, errReply) == tc.tracker {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	if got, err := checkReply(scrape, tx, actionScrape, 20); err != nil || len(got) != 20 {
		t.Fatalf("exact reply: %d bytes, %v", len(got), err)
	}
}
