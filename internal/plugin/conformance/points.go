// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package conformance

import (
	"bytes"
	"context"
	"crypto/sha1" //nolint:gosec // BitTorrent v1 info hashes are SHA-1 by definition.
	"encoding/base32"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/bencode"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

// T is the part of testing.T the checks use, so the suite also runs outside
// go test (lootarr plugin test) with a reporter that records each failure.
type T interface {
	Helper()
	Error(args ...any)
	Errorf(format string, args ...any)
	Fatal(args ...any)
	Fatalf(format string, args ...any)
	Cleanup(func())
}

var _ T = (*testing.T)(nil)

func ctx(t T) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	return c
}

func must(t T, what string, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: %v", what, err)
	}
}

// ── indexer ──────────────────────────────────────────────────────────────────

// Indexer checks caps, search, feed paging and resolve against a fixture-backed indexer.
func Indexer(t *testing.T, ix plugin.Indexer, req domain.SearchRequest) {
	t.Helper()
	must(t, "Test", ix.Test(ctx(t)))
	indexerCaps(t, ix)
	rels := indexerSearch(t, ix, req)
	indexerFeed(t, ix, req.Kind)
	p, err := ix.Resolve(ctx(t), rels[0])
	must(t, "Resolve", err)
	if p.Kind == "" || (p.URL == "" && len(p.Content) == 0) {
		t.Errorf("empty payload %+v", p)
	}
}

func indexerCaps(t *testing.T, ix plugin.Indexer) {
	t.Helper()
	caps, err := ix.Caps(ctx(t))
	must(t, "Caps", err)
	if len(caps.Modes) == 0 {
		t.Error("caps declare no search modes")
	}
}

func indexerSearch(t *testing.T, ix plugin.Indexer, req domain.SearchRequest) []domain.Release {
	t.Helper()
	rels, err := ix.Search(ctx(t), req)
	must(t, "Search", err)
	if len(rels) == 0 {
		t.Fatal("fixture search returned nothing")
	}
	for _, p := range releaseProblems(rels) {
		t.Error(p)
	}
	return rels
}

// releaseProblems lists incomplete or duplicate releases.
func releaseProblems(rels []domain.Release) []string {
	var out []string
	seen := map[string]bool{}
	for _, r := range rels {
		if r.ID == "" || r.Title == "" || r.Protocol == "" {
			out = append(out, "incomplete release "+r.ID)
		}
		if seen[r.ID] {
			out = append(out, "duplicate release id "+r.ID)
		}
		seen[r.ID] = true
	}
	return out
}

func indexerFeed(t *testing.T, ix plugin.Indexer, kind domain.MediaKind) {
	t.Helper()
	feed, cursor, err := ix.Feed(ctx(t), kind, "")
	must(t, "Feed", err)
	if len(feed) == 0 || cursor == "" {
		t.Errorf("first feed read: %d releases, cursor %q", len(feed), cursor)
	}
	again, _, err := ix.Feed(ctx(t), kind, cursor)
	must(t, "Feed(cursor)", err)
	if len(again) != 0 {
		t.Errorf("feed with newest cursor returned %d releases", len(again))
	}
}

// ── downloader ───────────────────────────────────────────────────────────────

// Downloader checks the add/list/control/remove lifecycle, including idempotent add,
// against a stateful fake client.
func Downloader(t T, d plugin.Downloader, add plugin.AddRequest) {
	t.Helper()
	must(t, "Test", d.Test(ctx(t)))
	if len(d.Protocols()) == 0 {
		t.Error("no protocols")
	}
	for range 2 {
		must(t, "EnsureCategory", d.EnsureCategory(ctx(t), add.Category, add.SavePath))
	}
	id := downloaderAdd(t, d, add)
	if !listed(t, d, add.Category, id) {
		t.Fatalf("download %s missing from List", id)
	}
	downloaderControl(t, d, id)
	DownloaderOptional(t, d, id, add.Category)
	downloaderArchive(t, d, add.Category)
	keeps := false
	if k, ok := plugin.As[plugin.DataKeeper](d); ok {
		keeps = k.KeepsDataOnRemove()
	}
	must(t, "Remove", d.Remove(ctx(t), id, !keeps))
	if listed(t, d, add.Category, id) {
		t.Errorf("download %s still listed after Remove", id)
	}
}

func downloaderAdd(t T, d plugin.Downloader, add plugin.AddRequest) string {
	t.Helper()
	id, err := d.Add(ctx(t), add)
	must(t, "Add", err)
	if id == "" {
		t.Fatal("Add returned an empty download id")
	}
	if again, err := d.Add(ctx(t), add); err != nil || again != id {
		t.Errorf("Add is not idempotent: %q then %q (%v)", id, again, err)
	}
	return id
}

func downloaderControl(t T, d plugin.Downloader, id string) {
	t.Helper()
	must(t, "Pause", d.Pause(ctx(t), id))
	must(t, "Resume", d.Resume(ctx(t), id))
	for _, p := range []plugin.Priority{plugin.PrioTop, plugin.PrioUp, plugin.PrioDown, plugin.PrioBottom} {
		must(t, "SetPriority "+string(p), d.SetPriority(ctx(t), id, p))
	}
}

// DownloaderOptional exercises every optional capability the downloader
// offers (as plugin.As sees it); a part a client cannot do may answer
// ErrUnsupported.
func DownloaderOptional(t T, d plugin.Downloader, id, category string) {
	t.Helper()
	for _, c := range optionalChecks {
		if err := c.run(ctx(t), d, id, category); err != nil && !errors.Is(err, plugin.ErrUnsupported) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

type optionalCheck struct {
	name string
	run  func(ctx context.Context, d plugin.Downloader, id, category string) error
}

func capCheck[C any](name string, fn func(ctx context.Context, c C, id, category string) error) optionalCheck {
	return optionalCheck{name, func(ctx context.Context, d plugin.Downloader, id, category string) error {
		c, ok := plugin.As[C](d)
		if !ok {
			return nil
		}
		return fn(ctx, c, id, category)
	}}
}

var optionalChecks = []optionalCheck{
	capCheck("Files", func(ctx context.Context, c plugin.FileLister, id, _ string) error {
		_, err := c.Files(ctx, id)
		return err
	}),
	capCheck("Trackers", func(ctx context.Context, c plugin.TrackerLister, id, _ string) error {
		_, err := c.Trackers(ctx, id)
		return err
	}),
	capCheck("SetPriorityLevel", func(ctx context.Context, c plugin.PriorityLeveler, id, _ string) error {
		return c.SetPriorityLevel(ctx, id, plugin.PrioHigh)
	}),
	capCheck("Recheck", func(ctx context.Context, c plugin.Rechecker, id, _ string) error { return c.Recheck(ctx, id) }),
	capCheck("Reannounce", func(ctx context.Context, c plugin.Reannouncer, id, _ string) error { return c.Reannounce(ctx, id) }),
	capCheck("SetCategory", func(ctx context.Context, c plugin.Categoriser, id, category string) error {
		return c.SetCategory(ctx, id, category)
	}),
	capCheck("Stats", func(ctx context.Context, c plugin.ClientStats, _, _ string) error { _, err := c.Stats(ctx); return err }),
	capCheck("SpeedLimits", func(ctx context.Context, c plugin.SpeedLimiter, _, _ string) error {
		l, err := c.SpeedLimits(ctx)
		if err != nil {
			return err
		}
		return c.SetSpeedLimits(ctx, l)
	}),
	capCheck("AltSpeed", func(ctx context.Context, c plugin.SpeedLimiter, _, _ string) error {
		on, err := c.AltSpeed(ctx)
		if err != nil {
			return err
		}
		return c.SetAltSpeed(ctx, on)
	}),
	capCheck("PauseAll", func(ctx context.Context, c plugin.GlobalPauser, _, _ string) error {
		if err := c.PauseAll(ctx); err != nil {
			return err
		}
		return c.ResumeAll(ctx)
	}),
}

// downloaderArchive checks, for a downloader with the archive capability,
// every torrent it lists in the category: a finished one carries a magnet
// naming its hash, and its export is the torrent of that hash, nothing yet
// (no metadata) or ErrUnsupported; an unfinished one has no seed phase.
func downloaderArchive(t T, d plugin.Downloader, category string) {
	t.Helper()
	a, ok := plugin.As[plugin.Archiver](d)
	if !ok {
		return
	}
	snaps, err := d.List(ctx(t), []string{category})
	must(t, "List", err)
	for _, s := range snaps {
		for _, p := range archiveProblems(ctx(t), a, s) {
			t.Error(p)
		}
	}
}

func archiveProblems(ctx context.Context, a plugin.Archiver, s plugin.Snapshot) []string {
	if s.State != domain.StateCompleted {
		if s.SeedPhase != plugin.SeedNone {
			return []string{fmt.Sprintf("unfinished torrent %s reports seed phase %q", s.DownloadID, s.SeedPhase)}
		}
		return nil
	}
	id := strings.ToLower(s.DownloadID)
	var out []string
	if magnetHash(s.Magnet) != id {
		out = append(out, fmt.Sprintf("finished torrent %s: magnet %q does not carry its hash", s.DownloadID, s.Magnet))
	}
	b, err := a.ExportTorrent(ctx, s.DownloadID)
	switch {
	case errors.Is(err, plugin.ErrUnsupported), err == nil && b == nil:
	case err != nil:
		out = append(out, fmt.Sprintf("ExportTorrent %s: %v", s.DownloadID, err))
	case infoHash(b) != id:
		out = append(out, fmt.Sprintf("ExportTorrent %s returned the torrent %q", s.DownloadID, infoHash(b)))
	}
	return out
}

// magnetHash is the lower-case hex info hash a magnet link names; "" when
// it names none.
func magnetHash(magnet string) string {
	u, err := url.Parse(magnet)
	if err != nil || u.Scheme != "magnet" {
		return ""
	}
	for _, xt := range u.Query()["xt"] {
		if h, ok := strings.CutPrefix(strings.ToLower(xt), "urn:btih:"); ok {
			return hexHash(h)
		}
	}
	return ""
}

// hexHash turns a v1 info hash written as 40 hex or 32 base32 characters
// into lower-case hex; a malformed one never yields a full hash.
func hexHash(h string) string {
	var raw []byte
	switch len(h) {
	case 40:
		raw, _ = hex.DecodeString(h)
	case 32:
		raw, _ = base32.StdEncoding.DecodeString(strings.ToUpper(h))
	}
	return hex.EncodeToString(raw)
}

// infoHash is the v1 info hash of a .torrent file (its info dictionary,
// encoded canonically); "" when the bytes are no torrent.
func infoHash(torrent []byte) string {
	v, _ := bencode.Decode(torrent)
	top, _ := v.(map[string]any)
	info, ok := top["info"]
	if !ok {
		return ""
	}
	var buf bytes.Buffer
	encode(&buf, info)
	sum := sha1.Sum(buf.Bytes()) //nolint:gosec // BitTorrent v1 info hashes are SHA-1 by definition.
	return hex.EncodeToString(sum[:])
}

// encode writes a decoded bencode value back, dictionary keys sorted.
func encode(buf *bytes.Buffer, v any) {
	switch x := v.(type) {
	case int64:
		fmt.Fprintf(buf, "i%de", x)
	case string:
		fmt.Fprintf(buf, "%d:%s", len(x), x)
	case []any:
		buf.WriteByte('l')
		for _, e := range x {
			encode(buf, e)
		}
		buf.WriteByte('e')
	case map[string]any:
		buf.WriteByte('d')
		for _, k := range slices.Sorted(maps.Keys(x)) {
			encode(buf, k)
			encode(buf, x[k])
		}
		buf.WriteByte('e')
	}
}

func listed(t T, d plugin.Downloader, category, id string) bool {
	t.Helper()
	snaps, err := d.List(ctx(t), []string{category})
	must(t, "List", err)
	for _, s := range snaps {
		if s.DownloadID == id {
			return true
		}
	}
	return false
}

// ── metadata ─────────────────────────────────────────────────────────────────

// Metadata checks search then lookup of one movie.
func Metadata(t *testing.T, m plugin.MovieMetadata, query string, year int) {
	t.Helper()
	must(t, "Test", m.Test(ctx(t)))
	res, err := m.SearchMovies(ctx(t), query, year)
	must(t, "SearchMovies", err)
	if len(res) == 0 || res[0].Title == "" || res[0].IDs["tmdb"] == "" {
		t.Fatalf("search result unusable: %+v", res)
	}
	rec, err := m.Movie(ctx(t), res[0].IDs)
	must(t, "Movie", err)
	if rec.Title != res[0].Title || rec.Year == 0 {
		t.Errorf("lookup mismatch: %+v vs %+v", rec, res[0])
	}
}

// ── media server ─────────────────────────────────────────────────────────────

// MediaServer checks refresh calls, including the empty set and repeats.
func MediaServer(t *testing.T, ms plugin.MediaServer, paths []string) {
	t.Helper()
	must(t, "Test", ms.Test(ctx(t)))
	must(t, "RefreshPaths(nil)", ms.RefreshPaths(ctx(t), nil))
	for range 2 {
		must(t, "RefreshPaths", ms.RefreshPaths(ctx(t), paths))
	}
}

// ── notifier ─────────────────────────────────────────────────────────────────

// Notifier checks schemes and a send.
func Notifier(t *testing.T, n plugin.Notifier, ev domain.Event, msg plugin.Message) {
	t.Helper()
	must(t, "Test", n.Test(ctx(t)))
	for _, p := range schemeProblems(n.Schemes()) {
		t.Error(p)
	}
	must(t, "Send", n.Send(ctx(t), ev, msg))
}

// schemeProblems lists missing or non-lower-case schemes.
func schemeProblems(schemes []string) []string {
	if len(schemes) == 0 {
		return []string{"no schemes"}
	}
	var out []string
	for _, s := range schemes {
		if s == "" || s != strings.ToLower(s) {
			out = append(out, "scheme "+s+" must be non-empty lower case")
		}
	}
	return out
}

// ── book metadata ────────────────────────────────────────────────────────────

// BookCase names the fixture lookups of a book metadata check.
type BookCase struct {
	Author      string // an author name the fixtures answer
	ISBN        string // an ISBN the fixtures know
	UnknownISBN string // an ISBN the fixtures do not know
}

// maxWorkPages bounds the pages a conforming provider serves for one author.
const maxWorkPages = 50

// BookMetadata checks that records carry ids, that an author's works paging
// ends and that an unknown ISBN answers ErrNotFound.
func BookMetadata(t T, m plugin.BookMetadata, c BookCase) {
	t.Helper()
	must(t, "Test", m.Test(ctx(t)))
	authors, err := m.SearchAuthors(ctx(t), c.Author)
	must(t, "SearchAuthors", err)
	if len(authors) == 0 || authors[0].ID == "" || authors[0].Name == "" {
		t.Fatalf("author search unusable: %+v", authors)
	}
	bookWorkPages(t, m, authors[0].ID)
	ed, work, err := m.EditionByISBN(ctx(t), c.ISBN)
	must(t, "EditionByISBN", err)
	if ed.ID == "" || work.ID == "" {
		t.Errorf("edition by isbn without ids: %+v %+v", ed, work)
	}
	if _, _, err := m.EditionByISBN(ctx(t), c.UnknownISBN); !errors.Is(err, plugin.ErrNotFound) {
		t.Errorf("unknown isbn: %v, want ErrNotFound", err)
	}
}

func bookWorkPages(t T, m plugin.BookMetadata, authorID string) {
	t.Helper()
	cursor := ""
	for range maxWorkPages {
		works, next, err := m.AuthorWorks(ctx(t), authorID, cursor)
		must(t, "AuthorWorks", err)
		for _, w := range works {
			if w.ID == "" {
				t.Errorf("work without id: %+v", w)
			}
		}
		if next == "" {
			return
		}
		cursor = next
	}
	t.Errorf("works paging did not end after %d pages", maxWorkPages)
}
