// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rescuer

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/rescue"
	"github.com/jrand0m/lootarr/internal/rotator"
)

// Errors of the rescue's entry points.
var (
	ErrNotFound       = errors.New("no such download or priority")
	ErrNoQuestion     = errors.New("this priority has no open question")
	ErrLevelGone      = errors.New("no release is left at that quality")
	ErrUnknownRelease = errors.New("this release is not among the rescue's releases; search again")
)

// NotEligibleError refuses a download that may not be prioritised.
type NotEligibleError struct{ Reason string }

func (e NotEligibleError) Error() string { return "this download cannot be prioritised: " + e.Reason }

// LimitError refuses a priority beyond the limit, with the current ones.
type LimitError struct {
	Max        int
	Priorities []View
}

func (e LimitError) Error() string {
	return fmt.Sprintf("%d downloads are prioritised already (the most allowed); stop one first", e.Max)
}

// BudgetError refuses a search beyond the politeness budget.
type BudgetError struct{ RetryAt time.Time }

func (e BudgetError) Error() string {
	return "the search limit is reached; try again after " + e.RetryAt.UTC().Format(time.RFC3339)
}

// ConfirmError asks to confirm a rejected release first.
type ConfirmError struct{ Summary string }

func (e ConfirmError) Error() string {
	return "this release was set aside (" + e.Summary + "); confirm to grab it anyway"
}

// RefusedError refuses a release that may never be grabbed by hand.
type RefusedError struct{ Reason string }

func (e RefusedError) Error() string { return "this release can never be grabbed: " + e.Reason }

// Seeders are a download's seeder counts.
type Seeders struct {
	Connected int        `json:"connected"`
	Scraped   *int       `json:"scraped,omitempty"`
	ScrapedAt *time.Time `json:"scrapedAt,omitempty"`
}

// View is a prioritised download (or, in a card, one that is not).
type View struct {
	ID            int64            `json:"id,omitempty"`
	DownloadID    int64            `json:"downloadId"`
	Title         string           `json:"title"`
	Kind          domain.MediaKind `json:"kind"`
	Item          domain.EventItem `json:"item"`
	Quality       string           `json:"quality,omitempty"`
	Step          string           `json:"step,omitempty"`
	Waiting       bool             `json:"waiting,omitempty"`
	Progress      float64          `json:"progress"`
	Speed         int64            `json:"speed"`
	Seeders       Seeders          `json:"seeders"`
	QueuePosition int              `json:"queuePosition,omitempty"`
	NoQueue       bool             `json:"noQueue,omitempty"`
	StartedAt     *time.Time       `json:"startedAt,omitempty"`
	StepSince     *time.Time       `json:"stepSince,omitempty"`
	Levels        []Rung           `json:"levels,omitempty"`
	AskedAt       *time.Time       `json:"askedAt,omitempty"`
	ListedAt      *time.Time       `json:"listedAt,omitempty"`
	Wider         bool             `json:"wider,omitempty"` // wider releases can be searched
}

// Rung is a lower quality on offer.
type Rung struct {
	Level   string `json:"level"`
	Seeders int    `json:"seeders"`
}

// Eligibility says whether a download may be prioritised.
type Eligibility struct {
	OK     bool   `json:"ok"`
	Reason string `json:"reason,omitempty"`
}

// Listing is list_priorities: the priorities, the limit and, for one
// download, its card.
type Listing struct {
	Priorities []View       `json:"priorities"`
	Max        int          `json:"max"`
	Download   *View        `json:"download,omitempty"`
	Eligible   *Eligibility `json:"eligible,omitempty"`
	Downloads  []View       `json:"downloads,omitempty"` // unfinished torrents, when asked
	Total      int          `json:"total,omitempty"`
	Query      string       `json:"query,omitempty"`
}

// Side is one download of a switch.
type Side struct {
	DownloadID int64  `json:"downloadId"`
	Title      string `json:"title"`
	Level      string `json:"level"`
	Seeders    int    `json:"seeders"`
}

// Switch is a replacement grabbed for a priority.
type Switch struct {
	From      Side              `json:"from"`
	To        Side              `json:"to"`
	Downgrade *domain.Downgrade `json:"downgrade,omitempty"`
}

// view renders a priority with its download's live state.
func (s *Service) view(ctx context.Context, p rescue.Priority, seen map[int64]rotator.Seen) View {
	v := s.downloadView(ctx, p.DownloadID, p.Kind, p.Title, seen)
	v.ID, v.Item, v.Step, v.Waiting = p.ID, p.Item, string(p.Step), p.Waiting
	v.StartedAt, v.StepSince = set(p.StartedAt), set(p.StepAt)
	v.AskedAt, v.ListedAt = set(p.AskedAt), set(p.ListedAt)
	if sc := p.Clock.Scrape; sc.OK {
		v.Seeders.Scraped, v.Seeders.ScrapedAt = &sc.Seeders, set(sc.At)
	}
	if p.Step == rescue.StepAsked {
		v.Levels = s.rungs(ctx, p)
	}
	_, v.Wider = p.Unit.Wider()
	return v
}

func (s *Service) downloadView(ctx context.Context, id int64, kind domain.MediaKind, title string, seen map[int64]rotator.Seen) View {
	v := View{DownloadID: id, Kind: kind, Title: title}
	d, ok, err := s.d.Queue.Download(ctx, id)
	if err == nil && ok {
		v.Title, v.Kind, v.Progress, v.Speed, v.Seeders.Connected = d.Title, d.Kind, d.Progress, d.Speed, d.Seeders
	}
	if sn, ok := seen[id]; ok && sn.Found {
		v.QueuePosition, v.NoQueue, v.Seeders.Connected = sn.Live.QueuePos, sn.NoQueue, sn.Live.Seeders
	}
	return v
}

func (s *Service) rungs(ctx context.Context, p rescue.Priority) []Rung {
	var out []Rung
	for _, o := range s.options(ctx, p) {
		out = append(out, Rung{Level: o.Level.Name, Seeders: o.Seeders})
	}
	return out
}

// views renders every priority, the latest pin first, with one look.
func (s *Service) views(ctx context.Context) []View {
	ps := s.sorted()
	seen := s.look(ctx, ps)
	out := make([]View, 0, len(ps))
	for _, p := range ps {
		out = append(out, s.view(ctx, p, seen))
	}
	return out
}

func (s *Service) look(ctx context.Context, ps []rescue.Priority) map[int64]rotator.Seen {
	var ids []int64
	for _, p := range ps {
		ids = append(ids, p.DownloadID)
	}
	if len(ids) == 0 {
		return nil
	}
	seen, err := s.d.Mover.Look(ctx, ids)
	s.warn("look", err)
	return seen
}

// set points at v, or is nil when v is the zero value.
func set[T comparable](v T) *T {
	var zero T
	if v == zero {
		return nil
	}
	return &v
}
