// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package mcp

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/indexers"
)

type fakeIndexers struct {
	tested []domain.ObjectKey
	res    indexers.TestResult
	err    error
}

func (f *fakeIndexers) Test(_ context.Context, key domain.ObjectKey) (indexers.TestResult, error) {
	f.tested = append(f.tested, key)
	return f.res, f.err
}

func TestHealthCarriesTheLinkToTheWebUIOnlyWithAPublicAddress(t *testing.T) {
	h := newHarness(t)
	h.s.d.Health = fakeHealth{list: []domain.IntegrationHealth{{Status: domain.HealthOK}, {Status: domain.HealthOK}, {Status: domain.HealthFailing}}}
	if out := h.ok(t, "get_health", nil, "3 integrations, 1 not ok"); out.Data["link"] != nil {
		t.Fatalf("a link without an address: %v", out.Data["link"])
	}
	cfg := &config.Config{MCP: h.cfg.Load().MCP}
	cfg.Server.PublicURL = "https://example.invalid/lootarr"
	h.cfg.Store(cfg)
	if out := h.ok(t, "get_health", nil); out.Data["link"] != "https://example.invalid/lootarr/#/system/health" {
		t.Fatalf("got %v", out.Data["link"])
	}
}

func TestTestIndexerUsesTheSettingsTestAndHonoursARateLimitWait(t *testing.T) {
	h := newHarness(t)
	d := h.s.d
	d.Indexers = nil
	if _, ok := New(d).byName["test_indexer"]; ok {
		t.Fatal("test_indexer without an indexer service")
	}
	ix := h.ix
	if out := h.ok(t, "test_indexer", map[string]any{"indexer": "x", "reason": "the health message"}, "x: ok"); out.Data["ok"] != true || out.Data["indexer"] != "x" {
		t.Fatalf("%v", out.Data)
	}
	if len(ix.tested) != 1 || ix.tested[0] != "x" {
		t.Fatalf("%v", ix.tested)
	}
	h.fails(t, "test_indexer", map[string]any{}, "indexer:")
	ix.res = indexers.TestResult{Class: "timeout", Message: "no answer"}
	h.fails(t, "test_indexer", map[string]any{"indexer": "x"}, "timeout: no answer")
	ix.err = indexers.ErrNotFound
	h.fails(t, "test_indexer", map[string]any{"indexer": "gone"}, indexers.ErrNotFound.Error())

	until := h.now.Add(10 * time.Minute)
	wait := domain.IntegrationHealth{Ref: domain.IntegrationRef{Type: "indexer", Key: "slow"}, Status: domain.HealthBackedOff, NextRetryAt: &until}
	h.s.d.Health = fakeHealth{list: []domain.IntegrationHealth{{Ref: domain.IntegrationRef{Type: "downloader", Key: "slow"}, Status: domain.HealthBackedOff}, wait}}
	ix.tested, ix.err, ix.res = nil, nil, indexers.TestResult{OK: true}
	h.fails(t, "test_indexer", map[string]any{"indexer": "slow"}, "slow is waiting out a rate limit until 2026-03-10T00:10:00Z")
	if len(ix.tested) != 0 {
		t.Fatal("asked during the wait")
	}
	h.ok(t, "test_indexer", map[string]any{"indexer": "other"}, "other: ok")
	h.now = until
	h.ok(t, "test_indexer", map[string]any{"indexer": "slow"}, "slow: ok")
	wait.NextRetryAt = nil
	h.s.d.Health = fakeHealth{list: []domain.IntegrationHealth{wait}}
	h.fails(t, "test_indexer", map[string]any{"indexer": "slow"}, "slow is waiting out a rate limit; lootarr asks again")
}

func TestCheckRootFoldersRunsTheCheckAndListsThem(t *testing.T) {
	h := newHarness(t)
	n := 0
	h.s.d.RootFolders = fakeRoots{checks: &n}
	h.ok(t, "check_root_folders", map[string]any{"reason": "the health message"}, "checked 1 root folders", "/movies")
	if n != 1 {
		t.Fatalf("checked %d times", n)
	}
	h.s.d.RootFolders = fakeRoots{checks: &n, checkErr: errBoom}
	h.fails(t, "check_root_folders", nil, "boom")
	h.s.d.RootFolders = fakeRoots{err: errBoom}
	h.fails(t, "check_root_folders", nil, "boom")
}

func TestInvokeRecordsReTestsWithTheirReason(t *testing.T) {
	h := newHarness(t)
	sub := h.bus.Subscribe(16, func(t domain.EventType) bool { return t == domain.EvMCPCalled })
	ctx := context.Background()
	if _, err := h.s.Invoke(ctx, "chatbot:phone", "get_health", nil); err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"test_downloader", "test_indexer", "check_root_folders"} {
		args, _ := json.Marshal(map[string]any{"downloader": "qbit", "indexer": "x", "reason": "Health message: " + tool})
		if _, err := h.s.Invoke(ctx, "chatbot:phone", tool, args); err != nil {
			t.Fatal(tool, err)
		}
		d := next(t, sub).Data.(CallData)
		if d.Tool != tool || d.Arguments["reason"] != "Health message: "+tool || d.Outcome != outcomeOK {
			t.Fatalf("%s: %+v", tool, d)
		}
		if h.s.byName[tool].Write {
			t.Errorf("%s needs only read scope", tool)
		}
	}
}
