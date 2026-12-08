// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"bytes"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

func TestTheSmallestRetryAfterIsHonoured(t *testing.T) {
	if got := Delay(4, time.Nanosecond, none); got != time.Nanosecond {
		t.Fatal(got)
	}
}

func TestAllowedCommandsNeverWarn(t *testing.T) {
	c, _, _ := newConv(t, &fakeTools{}, 1)
	if ok, warn := c.allow(1); !ok || warn {
		t.Fatal("no limiter: allowed without a warning")
	}
	l := newLimiter(10)
	if ok, warn := l.allow(1, t0); !ok || warn {
		t.Fatal("an accepted command warned")
	}
}

func TestTheTopOfTheByteRangeIsSkipped(t *testing.T) {
	// 248 = 256 - 256 % 31 would map to 'A' with a bias; it is skipped
	code, err := newCode(bytes.NewReader(append([]byte{248, 1, 2, 3, 4, 5, 6, 7, 8}, make([]byte, 16)...)))
	if err != nil || code != "BCDE-FGHJ" {
		t.Fatal(code, err)
	}
	if code, _ := newCode(bytes.NewReader(append([]byte{247, 1, 2, 3, 4, 5, 6, 7}, make([]byte, 16)...))); code[0] != codeAlphabet[247%len(codeAlphabet)] {
		t.Fatal("247 is a fair byte", code)
	}
}

func TestNotificationBodiesSkipEmptyLines(t *testing.T) {
	ev := domain.Event{Type: domain.EvImportCompleted, Items: []domain.EventItem{{Title: "Dune"}}}
	m, _, ok := notification(ev, []string{abi.NotifyImport})
	if !ok || len(m.Lines) != 1 || texts(m)[0] != "Imported: Dune" {
		t.Fatalf("%v", texts(m))
	}
}

func TestHealthDataThatCannotBeReadIsNotSent(t *testing.T) {
	// "from" is not text: the change cannot be read, though "to" says failing
	ev := domain.Event{Type: domain.EvHealthChanged, Data: map[string]any{"ref": domain.IntegrationRef{Type: "indexer", Key: "x"}, "from": 5, "to": "failing"}}
	if _, _, ok := notification(ev, []string{abi.NotifyHealth}); ok {
		t.Fatal("sent an unreadable change")
	}
}

func TestASlowSeedStillShowsItsUpload(t *testing.T) {
	if got := facts(torrent{State: "seeding", UpSpeed: 1, Progress: 1}); got != "100% · ↑ 1 B/s · seeding" {
		t.Fatal(got)
	}
}
