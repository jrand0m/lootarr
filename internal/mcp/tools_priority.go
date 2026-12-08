// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package mcp

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jrand0m/lootarr/internal/rescuer"
)

// Prioritiser runs the rescue of prioritised downloads (rescuer.Service).
type Prioritiser interface {
	List(ctx context.Context, req rescuer.ListRequest) (rescuer.Listing, error)
	Prioritise(ctx context.Context, id int64, by string) (rescuer.View, error)
	Stop(ctx context.Context, id int64, by string) (bool, error)
	Answer(ctx context.Context, id int64, answer, level, by string) (rescuer.Answered, error)
	Releases(ctx context.Context, id int64, page int, search string) (rescuer.ReleasePage, error)
	GrabRelease(ctx context.Context, id int64, releaseID string, confirm bool, by string) (rescuer.Picked, error)
}

// PrioritizeOut is prioritize_download's answer.
type PrioritizeOut struct {
	Priority rescuer.View `json:"priority"`
}

// StopOut is stop_priority's answer.
type StopOut struct {
	Ended bool `json:"ended"`
}

type listPrioritiesIn struct {
	DownloadID int64  `json:"downloadId"`
	Downloads  bool   `json:"downloads"`
	Query      string `json:"query"`
	Page       int    `json:"page"`
}

type priorityIDIn struct {
	ID int64 `json:"id"`
}

type answerPriorityIn struct {
	ID     int64  `json:"id"`
	Answer string `json:"answer"`
	Level  string `json:"level"`
}

type priorityReleasesIn struct {
	ID     int64  `json:"id"`
	Page   int    `json:"page"`
	Search string `json:"search"`
}

type grabPriorityReleaseIn struct {
	ID        int64  `json:"id"`
	ReleaseID string `json:"releaseId"`
	Confirm   bool   `json:"confirm"`
}

func (s *Service) priorityTools() []Tool {
	id := integer("A download's id (or, for a prioritised download, its priority's id).")
	return wiredTools(s.d.Priority != nil,
		Tool{Name: "list_priorities", Title: "List prioritised downloads",
			Description: "The prioritised downloads with their rescue step, seeders and progress, and the most allowed at once. With downloadId: that download's card and whether it can be prioritised. With downloads: a page of the unfinished torrents that are not prioritised, filtered by query in their titles.",
			Input: object(map[string]schema{"downloadId": integer("A download whose card to include."),
				"downloads": boolean("Include a page of the unfinished torrents (5 per page)."),
				"query":     str("Only torrents whose title contains this text."), "page": integer("1-based page of torrents.")}),
			Run: bind(s.listPriorities)},
		Tool{Name: "prioritize_download", Title: "Prioritise a download", Write: true, Idempotent: true,
			Description: "Pin an unfinished torrent on top of its client queue and watch it: when it has no seeders for 10 minutes or crawls, lootarr searches for a copy with more seeders, then offers lower qualities, then lists the other releases. A download already prioritised answers its current state. Errors: not_eligible, limit (stop one first).",
			Input:       object(map[string]schema{"id": integer("The download's id.")}, "id"), Run: bind(s.prioritizeDownload)},
		Tool{Name: "stop_priority", Title: "Stop prioritising a download", Write: true, Idempotent: true,
			Description: "Stop the rescue of a prioritised download; the download itself keeps going and goes back to the usual queue order.",
			Input:       object(map[string]schema{"id": id}, "id"), Run: bind(s.stopPriority)},
		Tool{Name: "answer_priority", Title: "Answer a prioritised download's question", Write: true,
			Description: "Answer the question of a starved prioritised download: level grabs the best-seeded release of that lower quality as its replacement, wait keeps waiting, others lists the other releases. Errors: no_question, level_gone (the list follows).",
			Input: object(map[string]schema{"id": id, "answer": enum("The answer.", "level", "wait", "others"),
				"level": str("The quality level to take, for answer level (e.g. 1080p).")}, "id", "answer"),
			Run: bind(s.answerPriority)},
		Tool{Name: "list_priority_releases", Title: "List a prioritised download's other releases",
			Description: "Page the other releases found for a prioritised download, the ones that can be grabbed first. search again asks the indexers anew; wider also lists releases of the whole season for an episode. Searches are limited to one per item per 30 minutes and six per hour (error budget).",
			Input: object(map[string]schema{"id": id, "page": integer("1-based page (5 releases each)."),
				"search": enum("Search before listing.", "again", "wider")}, "id"),
			Run: bind(s.listPriorityReleases)},
		Tool{Name: "grab_priority_release", Title: "Grab a prioritised download's other release", Write: true, OpenWorld: true,
			Description: "Grab a release from list_priority_releases: one covering everything the download holds replaces it (both race; the first import wins), one covering part of it is grabbed and prioritised beside it. A release set aside needs confirm; some can never be grabbed. Errors: needs_confirm, refused, limit, unknown_release.",
			Input: object(map[string]schema{"id": id, "releaseId": str("The release id from list_priority_releases."),
				"confirm": boolean("Grab a release set aside anyway.")}, "id", "releaseId"),
			Run: bind(s.grabPriorityRelease)},
	)
}

func (s *Service) listPriorities(ctx context.Context, in listPrioritiesIn) (Result, error) {
	l, err := s.d.Priority.List(ctx, rescuer.ListRequest{DownloadID: in.DownloadID, Downloads: in.Downloads, Query: in.Query, Page: in.Page})
	if err != nil {
		return Result{}, priorityErr(err)
	}
	return Result{Text: fmt.Sprintf("%d of %d prioritised", len(l.Priorities), l.Max), Data: l}, nil
}

func (s *Service) prioritizeDownload(ctx context.Context, in priorityIDIn) (Result, error) {
	v, err := s.d.Priority.Prioritise(ctx, in.ID, callerOf(ctx))
	if err != nil {
		return Result{}, priorityErr(err)
	}
	return Result{Text: "prioritised " + v.Title, Data: PrioritizeOut{Priority: v}}, nil
}

func (s *Service) stopPriority(ctx context.Context, in priorityIDIn) (Result, error) {
	ended, err := s.d.Priority.Stop(ctx, in.ID, callerOf(ctx))
	if err != nil {
		return Result{}, err
	}
	text := "nothing was prioritised"
	if ended {
		text = "no longer prioritised"
	}
	return Result{Text: text, Data: StopOut{Ended: ended}}, nil
}

func (s *Service) answerPriority(ctx context.Context, in answerPriorityIn) (Result, error) {
	if in.Answer == rescuer.AnswerLevel && in.Level == "" {
		return Result{}, invalidArg("level", "name the quality level to take")
	}
	a, err := s.d.Priority.Answer(ctx, in.ID, in.Answer, in.Level, callerOf(ctx))
	if err != nil {
		return Result{}, priorityErr(err)
	}
	text := "now at " + a.Priority.Step
	if a.Switched != nil {
		text = "switched to " + a.Switched.To.Title
	}
	return Result{Text: text, Data: a}, nil
}

func (s *Service) listPriorityReleases(ctx context.Context, in priorityReleasesIn) (Result, error) {
	p, err := s.d.Priority.Releases(ctx, in.ID, in.Page, in.Search)
	if err != nil {
		return Result{}, priorityErr(err)
	}
	return Result{Text: fmt.Sprintf("%d releases, page %d of %d", p.Total, p.Page, p.Pages), Data: p}, nil
}

func (s *Service) grabPriorityRelease(ctx context.Context, in grabPriorityReleaseIn) (Result, error) {
	p, err := s.d.Priority.GrabRelease(ctx, in.ID, in.ReleaseID, in.Confirm, callerOf(ctx))
	if err != nil {
		return Result{}, priorityErr(err)
	}
	text := "switched"
	if p.Added != nil {
		text = "grabbed and prioritised " + p.Added.Title
	}
	return Result{Text: text, Data: p}, nil
}

// PriorityError is a refusal of the rescue with a code a client can act
// on: not_found, not_eligible, limit, no_question, level_gone, budget,
// needs_confirm, refused, unknown_release.
type PriorityError struct{ Code, Msg string }

func (e PriorityError) Error() string { return e.Code + ": " + e.Msg }

// sentinelCodes are the rescue's plain refusals and their codes.
var sentinelCodes = []struct {
	err  error
	code string
}{
	{rescuer.ErrNotFound, "not_found"}, {rescuer.ErrNoQuestion, "no_question"}, {rescuer.ErrLevelGone, "level_gone"},
	{rescuer.ErrUnknownRelease, "unknown_release"},
}

// priorityErr codes the rescue's refusals; other errors pass through.
func priorityErr(err error) error {
	for _, c := range sentinelCodes {
		if errors.Is(err, c.err) {
			return PriorityError{Code: c.code, Msg: err.Error()}
		}
	}
	return typedPriorityErr(err)
}

// typedPriorityErr codes the refusals that carry what a client needs.
func typedPriorityErr(err error) error {
	var (
		ne rescuer.NotEligibleError
		le rescuer.LimitError
		be rescuer.BudgetError
		ce rescuer.ConfirmError
		re rescuer.RefusedError
	)
	switch {
	case errors.As(err, &ne):
		return PriorityError{Code: "not_eligible", Msg: ne.Reason}
	case errors.As(err, &le):
		return PriorityError{Code: "limit", Msg: fmt.Sprint(le.Max)}
	case errors.As(err, &be):
		return PriorityError{Code: "budget", Msg: be.RetryAt.UTC().Format(time.RFC3339)}
	case errors.As(err, &ce):
		return PriorityError{Code: "needs_confirm", Msg: ce.Summary}
	case errors.As(err, &re):
		return PriorityError{Code: "refused", Msg: re.Reason}
	}
	return err
}

type callerKey struct{}

// withCaller marks who calls a tool (an MCP client, a chat bot).
func withCaller(ctx context.Context, who string) context.Context {
	return context.WithValue(ctx, callerKey{}, who)
}

// callerOf is who calls the tool, "mcp" when unknown.
func callerOf(ctx context.Context) string {
	if who, ok := ctx.Value(callerKey{}).(string); ok && who != "" {
		return who
	}
	return "mcp"
}
