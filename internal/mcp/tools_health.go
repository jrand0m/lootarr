// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package mcp

import (
	"context"
	"fmt"
	"time"

	"github.com/jrand0m/lootarr/internal/affix"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/health"
	"github.com/jrand0m/lootarr/internal/indexers"
	"github.com/jrand0m/lootarr/internal/instances"
	"github.com/jrand0m/lootarr/internal/plugin"
)

// Indexers tests a saved indexer as its settings screen does and records
// the result in health (indexers.Service).
type Indexers interface {
	Test(ctx context.Context, key domain.ObjectKey) (indexers.TestResult, error)
}

// reasonArg is why a re-test is asked for; History keeps it with the call.
var reasonArg = str("Why the check is asked for, kept in History (e.g. what the health message showed).")

// healthPage is the web UI's health page, after the public address.
const healthPage = "/#/system/health"

// healthLink is the address of the health page, or "" without a public address.
func healthLink(publicURL string) string { return affix.Suffix(publicURL, healthPage) }

// healthTools re-check what the health page lists: an indexer and the root
// folders. Both are safe to repeat and change no setting.
func (s *Service) healthTools() []Tool {
	tools := []Tool{{Name: "check_root_folders", Title: "Check root folders", Audit: true,
		Description: "Check every root folder again now (that it exists, lootarr may write to it and it has free space) and record the result in health.",
		Input:       object(map[string]schema{"reason": reasonArg}), Run: bind(s.checkRootFolders)}}
	if s.d.Indexers != nil {
		tools = append(tools, Tool{Name: "test_indexer", Title: "Test an indexer", Audit: true, OpenWorld: true,
			Description: "Check that lootarr can reach and search an indexer now and record the result in health. Refused while the indexer waits out a rate limit it was given.",
			Input:       object(map[string]schema{"indexer": str("Indexer key (ref.key of an indexer in get_health)."), "reason": reasonArg}, "indexer"),
			Run:         bind(s.testIndexer)})
	}
	return tools
}

type reasonArgs struct {
	Reason string `json:"reason"`
}

func (s *Service) checkRootFolders(ctx context.Context, _ reasonArgs) (Result, error) {
	if err := s.d.RootFolders.Check(ctx); err != nil {
		return Result{}, err
	}
	roots, err := s.d.RootFolders.List(ctx)
	if err != nil {
		return Result{}, err
	}
	return Result{Text: fmt.Sprintf("checked %d root folders", len(roots)), Data: RootFoldersOut{RootFolders: roots}}, nil
}

type indexerArgs struct {
	Indexer string `json:"indexer"`
	Reason  string `json:"reason"`
}

func (s *Service) testIndexer(ctx context.Context, in indexerArgs) (Result, error) {
	if in.Indexer == "" {
		return Result{}, invalidArg("indexer", "give the indexer key from get_health")
	}
	key := domain.ObjectKey(in.Indexer)
	if h, ok := s.waiting(instances.RefOf(plugin.KindIndexer, key)); ok {
		return Result{}, fmt.Errorf("%s is waiting out a rate limit%s; lootarr asks again then", in.Indexer, untilText(h.NextRetryAt))
	}
	res, err := s.d.Indexers.Test(ctx, key)
	if err != nil {
		return Result{}, err
	}
	if !res.OK {
		return Result{}, fmt.Errorf("%s: %s", res.Class, res.Message)
	}
	return Result{Text: in.Indexer + ": ok", Data: IndexerTestOut{Indexer: in.Indexer, OK: true}}, nil
}

// waiting is ref's health record while it waits out a rate limit.
func (s *Service) waiting(ref domain.IntegrationRef) (domain.IntegrationHealth, bool) {
	for _, h := range s.d.Health.List() {
		if h.Ref == ref && health.Waiting(h, s.d.Now()) {
			return h, true
		}
	}
	return domain.IntegrationHealth{}, false
}

func untilText(t *time.Time) string {
	if t == nil {
		return ""
	}
	return " until " + t.UTC().Format(time.RFC3339)
}
