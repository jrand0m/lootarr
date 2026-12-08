// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package e2e

import (
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/testkit"
)

// A library folder lootarr may not write to blocks the import: the release
// is neither blocklisted nor replaced, and the download stays complete so a
// retry imports it once the folder is fixed.
func TestUnwritableLibraryBlocksWithoutRegrabbing(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs POSIX permissions and a user other than root")
	}
	s := start(t, []string{"movie.mkv"})
	s.tz.alt = true
	if err := os.Chmod(s.library, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(s.library, 0o755) })
	s.addMovie(t)
	testkit.Eventually(t, chainTimeout, "import.blocked in history", func() bool { return has(s.history(t), "import.blocked") })
	time.Sleep(500 * time.Millisecond) // a follow-up would have run by now
	if _, body := s.call(t, "GET", "/api/v1/blocklist", ""); strings.Contains(body, releaseTitle) {
		t.Fatalf("blocklisted: %s", body)
	}
	if s.qb.added(altHash) || has(s.history(t), "import.failed") {
		t.Fatal("another release was grabbed")
	}
	if _, body := s.call(t, "GET", "/api/v1/queue", ""); !strings.Contains(body, `"import-blocked"`) || !strings.Contains(body, "permission") {
		t.Fatalf("the download waits for a retry: %s", body)
	}
	if err := os.Chmod(s.library, 0o755); err != nil {
		t.Fatal(err)
	}
	if code, body := s.call(t, "POST", "/api/v1/queue/1/retry-import", ""); code >= 300 {
		t.Fatalf("retry: %d %s", code, body)
	}
	testkit.Eventually(t, chainTimeout, "the retry imports", func() bool { return has(s.history(t), "import.completed") })
}

// With a limit of one, the first download removed for an unsafe payload
// holds the movie: the clean alternative is not grabbed and Health says why.
func TestRepeatedFailuresHoldTheMovie(t *testing.T) {
	s := start(t, []string{"movie.mkv", "movie.mkv.scr"})
	s.tz.alt = true
	cfg := s.load(t, s.yaml+"automation:\n  repeatedFailures:\n    limit: 1\n")
	s.cfg.Store(cfg)
	s.app.OnConfig(cfg)
	s.addMovie(t)
	testkit.Eventually(t, chainTimeout, "download removed with files", s.qb.deletedWithFiles)
	testkit.Eventually(t, 10*time.Second, "held on Health", func() bool {
		_, body := s.call(t, "GET", "/api/v1/health/integrations", "")
		return strings.Contains(body, `"type":"held"`) && strings.Contains(body, `"status":"action_needed"`)
	})
	time.Sleep(500 * time.Millisecond) // the re-search has run by now
	if s.qb.added(altHash) {
		t.Fatal("a held movie got an automatic grab")
	}
}
