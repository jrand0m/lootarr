// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package rescue is the pure part of a prioritised download's rescue: the
// priority record and its steps, the starved clock, the ladder, which
// releases may replace a download, quality levels, the list of other
// releases and the search budget. The caller measures, persists, searches
// and grabs.
//
// The ladder: a prioritised download is pinned on top of its client queue
// (step pinned). Starved, lootarr searches its unit again and switches to an
// accepted release of the same shape and level or better with more seeders
// (more_seeders). Starved again, or nothing found, it asks whether to take a
// lower quality (asked). Starved again, declined, or nothing lower, it lists
// the other releases it found for a pick by hand (listed); after that it
// waits for the owner.
package rescue

import (
	"slices"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

// Step is the highest rung a priority reached.
type Step string

// Steps.
const (
	StepPinned      Step = "pinned"
	StepMoreSeeders Step = "more_seeders"
	StepAsked       Step = "asked"
	StepListed      Step = "listed"
)

// Action is what a starved priority does next.
type Action int

// Actions.
const (
	ActNone   Action = iota
	ActSearch        // search the unit anew for more seeders
	ActAsk           // offer lower qualities
	ActList          // list the other releases
)

// OnStarved is the next rung for a starved priority at step: after the list
// (or while the owner keeps waiting) nothing happens by itself.
func OnStarved(step Step, waiting bool) Action {
	switch {
	case step == StepPinned:
		return ActSearch
	case step == StepMoreSeeders:
		return ActAsk
	case step == StepAsked && !waiting:
		return ActList
	}
	return ActNone
}

// Unit is what a rescue searches: a movie, an album, one episode, or a
// season (a season pack; Seasons lists every season a multi-season pack
// covers).
type Unit struct {
	Kind      domain.MediaKind `json:"kind"`
	MovieID   int64            `json:"movieId,omitempty"`
	AlbumID   int64            `json:"albumId,omitempty"`
	SeriesID  int64            `json:"seriesId,omitempty"`
	Season    int              `json:"season,omitempty"`
	EpisodeID int64            `json:"episodeId,omitempty"`
	Seasons   []int            `json:"seasons,omitempty"`
}

// Wider is the unit of the wider releases: the season of an episode. Other
// units have none.
func (u Unit) Wider() (Unit, bool) {
	if u.Kind != domain.KindTV || u.EpisodeID == 0 {
		return Unit{}, false
	}
	return Unit{Kind: u.Kind, SeriesID: u.SeriesID, Season: u.Season}, true
}

// Pending is a grab saved before it is sent, so a restart never sends it
// twice.
type Pending struct {
	ReleaseID string    `json:"releaseId"`
	Title     string    `json:"title"`
	InfoHash  string    `json:"infoHash,omitempty"`
	At        time.Time `json:"at"`
}

// Priority is one prioritised download and its rescue. It keeps its id
// across switches: DownloadID moves to the replacement.
type Priority struct {
	ID         int64            `json:"-"`
	DownloadID int64            `json:"-"`
	Downloader domain.ObjectKey `json:"downloader"`
	Kind       domain.MediaKind `json:"kind"`
	Title      string           `json:"title"`
	Item       domain.EventItem `json:"item"`
	Unit       Unit             `json:"unit"`
	Links      []domain.ItemRef `json:"links"`
	Level      Level            `json:"level"`
	Step       Step             `json:"step"`
	Waiting    bool             `json:"waiting,omitempty"`
	StepAt     time.Time        `json:"stepAt"`
	Clock      Clock            `json:"clock"`
	PinnedAt   time.Time        `json:"pinnedAt"`
	StartedAt  time.Time        `json:"startedAt"`
	Tried      []string         `json:"tried,omitempty"`
	Pending    *Pending         `json:"pending,omitempty"`
	SearchDue  time.Time        `json:"searchDue,omitempty"`
	AskedAt    time.Time        `json:"askedAt,omitempty"`
	ListedAt   time.Time        `json:"listedAt,omitempty"`
	Searched   time.Time        `json:"searched,omitempty"` // last rescue search sent anew
}

// Enter moves the priority to a step with a fresh clock; the download's
// measure and scrape carry over, so the next minute counts.
func (p Priority) Enter(step Step, now time.Time) Priority {
	p.Step, p.StepAt, p.Waiting = step, now, false
	p.Clock = Clock{Measure: p.Clock.Measure, Scrape: p.Clock.Scrape}
	return p
}

// Switch moves the priority to its replacement: same step and id, a fresh
// clock and scrape, the replacement's level; the old hash stays tried.
func (p Priority) Switch(download int64, title string, level Level, hash string, now time.Time) Priority {
	p.DownloadID, p.Title, p.Level = download, title, level
	p.Tried = addTried(p.Tried, hash)
	p.StepAt, p.Waiting, p.Pending, p.Clock = now, false, nil, Clock{}
	return p
}

// ListExpiry is how long a shown list waits for a pick before the priority
// ends.
const ListExpiry = 7 * 24 * time.Hour

// ListExpired reports a list shown ListExpiry ago without a pick.
func (p Priority) ListExpired(now time.Time) bool {
	return p.Step == StepListed && !p.ListedAt.IsZero() && now.Sub(p.ListedAt) >= ListExpiry
}

func addTried(tried []string, key string) []string {
	if key == "" || slices.Contains(tried, key) {
		return tried
	}
	return append(tried, key)
}

// Refusal reasons of Eligible.
const (
	NotTorrent    = "usenet"
	NotKind       = "books"
	NotHeld       = "held"
	NotActive     = "kind_not_active"
	NotUnfinished = "finished"
)

// Eligible reports whether a download lootarr grabbed may be prioritised:
// an unfinished torrent of a movie, TV or music item in an active kind, not
// on hold; else why not.
func Eligible(d domain.Download, mode domain.KindMode) (bool, string) {
	switch {
	case d.Protocol != domain.ProtoTorrent:
		return false, NotTorrent
	case d.Kind == domain.KindBook:
		return false, NotKind
	case d.OnHold():
		return false, NotHeld
	case !unfinished(d.State):
		return false, NotUnfinished
	case mode != domain.ModeActive:
		return false, NotActive
	}
	return true, ""
}

func unfinished(s domain.DownloadState) bool {
	return s == domain.StateQueued || s == domain.StateDownloading || s == domain.StateStalled
}
