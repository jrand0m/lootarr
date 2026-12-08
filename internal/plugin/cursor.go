// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package plugin

import (
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

// Classes for sites that need the owner to act on a session.
const (
	ClassChallenge      FailureClass = "challenge"
	ClassSessionExpired FailureClass = "session_expired"
)

// feedCursor is a parsed "<publish time RFC3339>|<release id>" cursor; an
// empty or unreadable one is the zero time, before every dated release.
type feedCursor struct {
	at time.Time
	id string
}

func parseCursor(c string) feedCursor {
	ts, id, _ := strings.Cut(c, "|")
	at, _ := time.Parse(time.RFC3339Nano, ts)
	return feedCursor{at: at, id: id}
}

// before: the release is newer than the cursor, or has no publish time and
// so cannot be placed against it.
func (c feedCursor) before(r domain.Release) bool {
	return r.PublishedAt.IsZero() || r.PublishedAt.After(c.at) || (r.PublishedAt.Equal(c.at) && r.ID != c.id)
}

// NewerThan keeps the releases newer than a feed cursor and returns the
// advanced cursor. An empty cursor keeps everything. The cursor never moves
// backwards and only dated releases move it; a release without a publish
// time is kept on every read, because dropping it would lose it for good.
func NewerThan(rels []domain.Release, cursor string) ([]domain.Release, string) {
	cur := parseCursor(cursor)
	var fresh []domain.Release
	var newest *domain.Release
	for i, r := range rels {
		if cur.before(r) {
			fresh = append(fresh, r)
		}
		if newest == nil || r.PublishedAt.After(newest.PublishedAt) {
			newest = &rels[i]
		}
	}
	if newest == nil || !newest.PublishedAt.After(cur.at) {
		return fresh, cursor
	}
	return fresh, newest.PublishedAt.Format(time.RFC3339Nano) + "|" + newest.ID
}
