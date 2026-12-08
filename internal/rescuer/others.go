// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rescuer

import (
	"context"
	"slices"
	"time"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/rescue"
)

// Answers to the step-3 question.
const (
	AnswerLevel  = "level"
	AnswerWait   = "wait"
	AnswerOthers = "others"
)

// Answered is what an answer did.
type Answered struct {
	Priority View    `json:"priority"`
	Switched *Switch `json:"switched,omitempty"`
}

// Answer answers the step-3 question: a level grabs that level's best
// seeded release as the replacement with a recorded downgrade (the press is
// the confirmation), "wait" leaves the ladder idle, "others" lists the other
// releases.
func (s *Service) Answer(ctx context.Context, id int64, answer, level, by string) (Answered, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.find(id)
	if err != nil {
		return Answered{}, err
	}
	if p.Step != rescue.StepAsked {
		return Answered{}, ErrNoQuestion
	}
	var sw *Switch
	switch answer {
	case AnswerWait:
		p.Waiting = true
	case AnswerOthers:
		p = s.list(ctx, p, "")
	default:
		p, sw, err = s.downgrade(ctx, p, level, by) // a level gone lists the others
	}
	if serr := s.save(ctx, p); err == nil {
		err = serr
	}
	if err != nil {
		return Answered{}, err
	}
	return Answered{Priority: s.view(ctx, p, s.look(ctx, []rescue.Priority{p})), Switched: sw}, nil
}

// downgrade grabs the best-seeded release of the chosen lower level.
func (s *Service) downgrade(ctx context.Context, p rescue.Priority, level, by string) (rescue.Priority, *Switch, error) {
	opts := s.options(ctx, p)
	i := slices.IndexFunc(opts, func(o rescue.Option) bool { return o.Level.Name == level })
	if i < 0 {
		return s.list(ctx, p, "no release left at "+level), nil, ErrLevelGone
	}
	down := &domain.Downgrade{From: p.Level.Name, To: level, By: by}
	from := s.side(ctx, p)
	next, err := s.switchTo(ctx, p, opts[i].Cand, p.Unit, automation.HintGrab{Override: true, Confirm: true, Downgrade: down}, by)
	if err != nil {
		return p, nil, err
	}
	return next, &Switch{From: sideOfEvent(from), To: Side{DownloadID: next.DownloadID, Title: next.Title, Level: level,
		Seeders: opts[i].Seeders}, Downgrade: down}, nil
}

func sideOfEvent(s domain.PrioritySide) Side {
	return Side{DownloadID: s.DownloadID, Title: s.Title, Level: s.Level, Seeders: s.Seeders}
}

// Searches of the release list.
const (
	SearchAgain = "again"
	SearchWider = "wider"
)

// ReleasePage is one page of the other releases.
type ReleasePage struct {
	Lines      []rescue.Line `json:"lines"`
	Page       int           `json:"page"`
	Pages      int           `json:"pages"`
	Total      int           `json:"total"`
	SearchedAt *time.Time    `json:"searchedAt,omitempty"`
	Wider      bool          `json:"wider,omitempty"` // wider releases can be searched
}

// Releases pages the other releases of a priority; search "again" asks
// the indexers anew for the unit and "wider" for the wider unit, within the
// budget.
func (s *Service) Releases(ctx context.Context, id int64, page int, search string) (ReleasePage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.find(id)
	if err != nil {
		return ReleasePage{}, err
	}
	if err := s.searchFor(ctx, &p, search); err != nil {
		return ReleasePage{}, err
	}
	lines := s.lines(ctx, p)
	out := ReleasePage{Total: len(lines), SearchedAt: set(p.Searched)}
	out.Lines, out.Page, out.Pages = rescue.Page(lines, page)
	_, out.Wider = p.Unit.Wider()
	return out, nil
}

// searchFor runs the asked search: "again" asks the indexers anew for the
// unit within the budget (beyond it the search is refused); "wider" asks
// anew for the wider unit when the budget allows, else decides its stored
// answers again.
func (s *Service) searchFor(ctx context.Context, p *rescue.Priority, search string) error {
	switch search {
	case SearchAgain:
		return s.searchUnit(ctx, p, p.Unit, false)
	case SearchWider:
		if w, ok := p.Unit.Wider(); ok {
			return s.searchUnit(ctx, p, w, true)
		}
	}
	return nil
}

func (s *Service) searchUnit(ctx context.Context, p *rescue.Priority, u rescue.Unit, wider bool) error {
	now := s.d.Now()
	fresh, retry := s.allowed(ctx, p.Item.Ref.String(), now)
	if !fresh && !wider {
		return BudgetError{RetryAt: retry}
	}
	if fresh {
		s.warn("search log", s.d.Store.AddSearch(ctx, rescueSearch(now, *p)))
	}
	ds, _, err := s.d.Kinds.Search(ctx, u, p.DownloadID, fresh)
	if err != nil {
		return err
	}
	s.keep(p.ID, ds, wider)
	if !fresh {
		return nil
	}
	p.Searched = now
	return s.save(ctx, *p)
}

// Picked is what a grab from the list did: a replacement, or a new priority
// beside the old one when the release covers only part of it.
type Picked struct {
	Switched *Switch `json:"switched,omitempty"`
	Added    *View   `json:"added,omitempty"`
}

// GrabRelease grabs a release of the list. One that covers everything the
// download links replaces it; one that covers part of it is grabbed and
// prioritised beside it. A "confirm" release needs confirm; "never" is
// refused.
func (s *Service) GrabRelease(ctx context.Context, id int64, releaseID string, confirm bool, by string) (Picked, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.find(id)
	if err != nil {
		return Picked{}, err
	}
	c, u, err := s.pick(ctx, p, releaseID)
	if err != nil {
		return Picked{}, err
	}
	if err := allowedByHand(c, confirm); err != nil {
		return Picked{}, err
	}
	if rescue.Covers(p.Links, c.Decision.ItemRefs) {
		return s.replace(ctx, p, c, u, by)
	}
	return s.beside(ctx, p, c, u, by)
}

// unitAnswers are decided releases with the unit they were searched for.
type unitAnswers struct {
	ds []automation.Decided
	u  rescue.Unit
}

// pick finds a release of the list with the unit it was searched for.
func (s *Service) pick(ctx context.Context, p rescue.Priority, releaseID string) (rescue.Cand, rescue.Unit, error) {
	lists := []unitAnswers{{s.decided(ctx, p), p.Unit}}
	if w, ok := p.Unit.Wider(); ok {
		lists = append(lists, unitAnswers{s.answers[p.ID].wider, w})
	}
	for _, l := range lists {
		for _, c := range rescue.Cands(p.Kind, l.ds, p.Tried) {
			if c.Release.ID == releaseID {
				return c, l.u, nil
			}
		}
	}
	return rescue.Cand{}, rescue.Unit{}, ErrUnknownRelease
}

func allowedByHand(c rescue.Cand, confirm bool) error {
	switch rescue.ModeOf(c.Decision) {
	case rescue.GrabNever:
		return RefusedError{Reason: firstReason(c.Decision)}
	case rescue.GrabConfirm:
		if !confirm {
			return ConfirmError{Summary: firstReason(c.Decision)}
		}
	}
	return nil
}

func firstReason(d domain.Decision) string {
	if len(d.Reasons) == 0 {
		return ""
	}
	r := d.Reasons[0]
	if r.Summary != "" {
		return r.Summary
	}
	return r.Message
}

// replace grabs a pick that covers every link as the replacement.
func (s *Service) replace(ctx context.Context, p rescue.Priority, c rescue.Cand, u rescue.Unit, by string) (Picked, error) {
	from := s.side(ctx, p)
	next, err := s.switchTo(ctx, p, c, u, automation.HintGrab{Override: true, Confirm: true}, by)
	if err != nil {
		return Picked{}, err
	}
	return Picked{Switched: &Switch{From: sideOfEvent(from), To: Side{DownloadID: next.DownloadID, Title: next.Title,
		Level: c.Level.Name, Seeders: c.Release.Seeders}}}, nil
}

// beside grabs a pick that covers part of the download and prioritises it
// too (the limit applies; no racing group).
func (s *Service) beside(ctx context.Context, p rescue.Priority, c rescue.Cand, u rescue.Unit, by string) (Picked, error) {
	if len(s.prios) >= s.d.Max() {
		return Picked{}, LimitError{Max: s.d.Max(), Priorities: s.views(ctx)}
	}
	g, _, err := s.d.Kinds.Grab(ctx, u, c.Release, automation.HintGrab{Override: true, Confirm: true, Downloader: p.Downloader})
	if err != nil {
		return Picked{}, err
	}
	nd, err := s.grabbed(ctx, g)
	if err != nil {
		return Picked{}, err
	}
	np, err := s.newPriority(ctx, nd.ID)
	if err != nil {
		return Picked{}, err
	}
	if np, err = s.create(ctx, np); err != nil {
		return Picked{}, err
	}
	v := s.started(ctx, np, by)
	return Picked{Added: &v}, nil
}
