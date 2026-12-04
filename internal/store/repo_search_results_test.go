package store

import (
	"context"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/nice/nicetest"
)

func TestSearchResultsStore(t *testing.T) {
	s := open(t, t.TempDir())
	nicetest.Contract(t, s.SearchResults())
	var body, links string
	_ = s.R().QueryRowContext(context.Background(), "SELECT releases, links_sealed FROM search_results LIMIT 1").Scan(&body, &links)
	if body == "" || strings.Contains(body, "passkey") || strings.Contains(links, "passkey") || strings.Contains(body+links, "magnet:") {
		t.Fatalf("links stored in clear: %s %s", body, links)
	}
}
