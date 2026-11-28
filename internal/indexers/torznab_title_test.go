package indexers

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// A single-indexer endpoint names the indexer; the combined one does not,
// even when only one indexer runs.
func TestTorznabServerTitle(t *testing.T) {
	r := newRig(t)
	m := mux{http.NewServeMux()}
	r.s.Mount(m)
	_ = r.s.SetTorznab(context.Background(), true)
	for path, want := range map[string]string{
		"/torznab/fromcfg/api?t=caps&apikey=key": `<server title="lootarr: From config">`,
		"/torznab/all/api?t=caps&apikey=key":     `<server title="lootarr">`,
	} {
		if code, body := call(t, m, "GET", path, ""); code != 200 || !strings.Contains(body, want) {
			t.Errorf("%s: %d %s", path, code, body)
		}
	}
}
