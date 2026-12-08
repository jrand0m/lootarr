// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package torznab

import (
	"context"
	"net/url"
	"strconv"

	"github.com/jrand0m/lootarr/internal/domain"
)

// defaultPage is the page size asked for when the indexer advertises no
// larger maximum.
const defaultPage = 100

// SearchAll runs the same query Search would and pages through its answer
// with offset and limit, up to req.Limit releases (one page when 0). The
// answer is complete only when the indexer proved it: the reported total was
// reached, or a page came back shorter than an advertised page size.
func (ix *Indexer) SearchAll(ctx context.Context, req domain.SearchRequest) ([]domain.Release, bool, error) {
	caps, err := ix.capsOrLoad(ctx)
	if err != nil {
		return nil, false, err
	}
	w := newWindow(req.Limit, caps.Limit)
	text, hasText := ix.textQuery(req, caps)
	if q, ok := ix.idQuery(req, caps); ok {
		rels, complete, err := ix.pages(ctx, q, w)
		if err != nil || len(rels) > 0 || !hasText {
			return rels, complete, err
		}
	}
	if hasText {
		return ix.pages(ctx, text, w)
	}
	return nil, false, nil
}

// window is how a search pages: size per page, want in all, and whether the
// page size is the indexer's own (so a short page proves the end).
type window struct {
	size, want int
	known      bool
}

func newWindow(limit, capsMax int) window {
	w := window{size: defaultPage}
	if capsMax > 0 {
		w.size, w.known = min(capsMax, defaultPage), true
	}
	w.want = max(limit, w.size)
	return w
}

// pages fetches pages until the answer is complete, the window is full, the
// indexer reports more than fits, or a page brings nothing new (the indexer
// ignores the offset). A failed later page ends the search with what came.
func (ix *Indexer) pages(ctx context.Context, q url.Values, w window) ([]domain.Release, bool, error) {
	var out []domain.Release
	seen := map[string]bool{}
	for off := 0; ; off += w.size {
		q.Set("limit", strconv.Itoa(w.size))
		q.Set("offset", strconv.Itoa(off))
		p, err := ix.page(ctx, q)
		if err != nil {
			return failedPage(out, off, err)
		}
		added := 0
		for _, rel := range ix.releases(p.items) {
			if !seen[rel.ID] {
				seen[rel.ID] = true
				out = append(out, rel)
				added++
			}
		}
		if done, complete := w.after(off, len(p.items), added, len(out), p.total); done {
			return out, complete, nil
		}
	}
}

// failedPage ends a search at a failed page: the first page fails the
// search, a later one ends it with what came, not complete.
func failedPage(out []domain.Release, off int, err error) (rels []domain.Release, complete bool, _ error) {
	if off == 0 {
		return nil, complete, err
	}
	return out, complete, nil
}

// after judges a page: whether to stop and whether the answer is complete.
func (w window) after(off, items, added, have, total int) (done, complete bool) {
	switch {
	case off > 0 && added == 0:
		done = true
	case total != unknownTotal && have >= total:
		done, complete = true, true
	case items < w.size:
		done, complete = true, w.known
	case have >= w.want, total > w.want:
		done = true
	}
	return done, complete
}
