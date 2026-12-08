// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package torznab

import (
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

func TestPubDatesAreReadLeniently(t *testing.T) {
	ix := newIndexer(t, "http://127.0.0.1:1", nil)
	want := time.Date(2021, 11, 15, 15, 0, 0, 0, time.UTC)
	for _, in := range []string{
		"Mon, 15 Nov 2021 15:00:00 +0000", "Mon, 15 Nov 2021 10:00 EST", "15 Nov 2021 15:00:00", "2021-11-15T16:00:00+01:00", "1636988400",
	} {
		rel, _, ok := ix.release(rssItem{Title: "x", GUID: "g", PubDate: in})
		if !ok || !rel.PublishedAt.Equal(want) {
			t.Errorf("%q read as %v", in, rel.PublishedAt)
		}
	}
	if rel, _, _ := ix.release(rssItem{Title: "x", GUID: "g", PubDate: "sometime"}); !rel.PublishedAt.IsZero() {
		t.Errorf("unreadable date must stay unknown: %v", rel.PublishedAt)
	}
}

const undatedFeed = `<rss><channel>
<item><title>Undated.2021.1080p-GRP</title><guid>undated</guid><link>/dl/u.torrent</link><pubDate>someday</pubDate></item>
<item><title>Dated.2021.1080p-GRP</title><guid>dated</guid><link>/dl/d.torrent</link><pubDate>Mon, 15 Nov 2021 10:00:00 +0000</pubDate></item>
</channel></rss>`

func TestFeedKeepsUndatedItemsAndMovesOnDatedOnes(t *testing.T) {
	f := newFake(t)
	f.results = undatedFeed
	ix := newIndexer(t, f.srv.URL, nil)
	rels, cur, err := ix.Feed(t.Context(), domain.KindMovie, "")
	if err != nil || len(rels) != 2 || cur != "2021-11-15T10:00:00Z|dated" {
		t.Fatalf("first read: %v %d %q", err, len(rels), cur)
	}
	rels, again, err := ix.Feed(t.Context(), domain.KindMovie, cur)
	if err != nil || len(rels) != 1 || rels[0].ID != "undated" || again != cur {
		t.Fatalf("undated item dropped or cursor moved: %v %v %q", err, rels, again)
	}
}

func TestBrokenCapsFallBackToTextSearch(t *testing.T) {
	for name, caps := range map[string]string{
		"garbage":       "<html>not caps</html>",
		"no modes":      "<caps><searching/></caps>",
		"not supported": `<error code="203" description="Function not available"/>`,
	} {
		t.Run(name, func(t *testing.T) {
			f := newFake(t)
			f.caps = caps
			ix := newIndexer(t, f.srv.URL, nil)
			rels, err := ix.Search(t.Context(), movieReq())
			if err != nil || len(rels) != 2 {
				t.Fatalf("search failed with broken caps: %v %d", err, len(rels))
			}
			if q := f.last(); q.Get("t") != "search" || q.Get("q") != "Some Movie 2021" || q.Get("cat") != "2000" {
				t.Errorf("default caps search %v", q)
			}
			if err := ix.Test(t.Context()); err == nil {
				t.Error("the indexer test must still report the broken caps")
			}
			c, err := ix.Caps(t.Context())
			if err != nil || len(c.Modes) != 1 || c.Modes[0] != domain.SearchText || c.Categories[2000] == "" {
				t.Errorf("default caps %+v %v", c, err)
			}
		})
	}
}

func TestCapsFailuresThatAreNotTheDocumentStillFail(t *testing.T) {
	f := newFake(t)
	f.caps = `<error code="100" description="Incorrect user credentials"/>`
	ix := newIndexer(t, f.srv.URL, nil)
	if _, err := ix.Search(t.Context(), movieReq()); plugin.ClassOf(err) != plugin.ClassAuth {
		t.Errorf("auth failure hidden: %v", err)
	}
	if _, _, err := ix.SearchAll(t.Context(), movieReq()); plugin.ClassOf(err) != plugin.ClassAuth {
		t.Errorf("auth failure hidden from paged search: %v", err)
	}
}

func TestCapsRecoverAfterAGoodTest(t *testing.T) {
	f := newFake(t)
	f.caps = "<html>"
	ix := newIndexer(t, f.srv.URL, nil)
	if _, err := ix.Search(t.Context(), movieReq()); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.caps = ""
	f.mu.Unlock()
	if err := ix.Test(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := ix.Search(t.Context(), movieReq()); err != nil || f.last().Get("t") != "movie" {
		t.Errorf("real caps not used after a good test: %v %v", err, f.last())
	}
}
