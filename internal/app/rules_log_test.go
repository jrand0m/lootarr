// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/importer"
	"github.com/jrand0m/lootarr/internal/rotation"
	"github.com/jrand0m/lootarr/internal/rotator"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/testkit"
)

// ruleJob starts the app with the rule in mode, seeds a candidate and runs
// the rule's job; it returns the log and the rule.acted events.
func ruleJob(t *testing.T, rule, job, mode string, seed func(*fedApp)) (string, []domain.Event) {
	t.Helper()
	cfg := federationConfig(t.TempDir(), false)
	cfg.RuleModes = map[string]string{rule: mode}
	logs := &syncBuffer{}
	f := startFedAppLogged(t, cfg, logs)
	acted := f.bus.Subscribe(16, func(et domain.EventType) bool { return et == domain.EvRuleActed })
	defer acted.Close()
	seed(f)
	if err := f.jobs.RunNow(job); err != nil {
		t.Fatal(err)
	}
	testkit.Eventually(t, 5*time.Second, "rule run logged", func() bool { return strings.Contains(logs.String(), `msg="rule run" rule=`+rule) })
	var events []domain.Event
	for {
		wait, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		ev, err := acted.Next(wait)
		cancel()
		if err != nil {
			return logs.String(), events
		}
		events = append(events, ev)
	}
}

// seedRecycled leaves a file recycled eight days ago.
func seedRecycled(t *testing.T) func(*fedApp) {
	return func(f *fedApp) {
		dir := t.TempDir()
		to := filepath.Join(dir, "entry", "old.mkv")
		_ = os.MkdirAll(filepath.Dir(to), 0o755)
		_ = os.WriteFile(to, []byte("x"), 0o644)
		undo, _ := json.Marshal(map[string]string{"from": filepath.Join(dir, "old.mkv"), "to": to})
		ctx := context.Background()
		rules := f.a.d.Store.Rules()
		at := time.Now().Add(-8 * 24 * time.Hour)
		run, _ := rules.StartRun(ctx, importer.RuleItemDelete, "live", at)
		if _, err := rules.AddAction(ctx, store.RuleAction{RunID: run, RuleID: importer.RuleItemDelete, Mode: "live", Candidate: to,
			Classification: "acted", Status: "acted", Undo: string(undo), CreatedAt: at}); err != nil {
			t.Fatal(err)
		}
	}
}

// seedDead leaves a torrent that the rotation proved dead.
func seedDead(t *testing.T) func(*fedApp) {
	return func(f *fedApp) {
		ctx := context.Background()
		ref := domain.ItemRef{Kind: domain.KindMovie, ID: 1}
		_, d, err := f.a.d.Store.Queue().CreateGrab(ctx, domain.Grab{Kind: domain.KindMovie, ItemRefs: []domain.ItemRef{ref}, Downloader: "a", DownloadID: "h"},
			domain.Download{Downloader: "a", DownloadID: "h", Kind: domain.KindMovie, State: domain.StateStalled, Protocol: domain.ProtoTorrent,
				AddedAt: time.Now(), Links: []domain.DownloadLink{{Item: ref, Status: domain.LinkPending}}})
		if err != nil {
			t.Fatal(err)
		}
		_ = f.a.Queue.Poll(ctx)
		rec := rotation.Record{DownloadID: d.ID, Phase: rotation.Waiting, Trials: rotation.DeadTrials,
			FirstSeen: time.Now().Add(-72 * time.Hour), ScrapedAt: time.Now().Add(-time.Minute)}
		if err := f.a.d.Store.Rotation().Save(ctx, []rotation.Record{rec}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRuleJobsLogAndRecordWhatTheyDid(t *testing.T) {
	cases := []struct {
		rule, job string
		seed      func(*testing.T) func(*fedApp)
		evidence  string
	}{
		{importer.RuleRecyclePurge, PurgeJob, seedRecycled, "recycledAt"},
		{rotator.RuleDeadRelease, rotator.DeadJob, seedDead, "trials"},
	}
	for _, c := range cases {
		t.Run(c.rule+" live", func(t *testing.T) {
			logs, acted := ruleJob(t, c.rule, c.job, "live", c.seed(t))
			if !strings.Contains(logs, `msg="rule acted" rule=`+c.rule) || !strings.Contains(logs, "counts=map[acted:1]") {
				t.Fatalf("log:\n%s", logs)
			}
			if len(acted) != 1 {
				t.Fatalf("history: %+v", acted)
			}
			data := acted[0].Data.(domain.RuleEventData)
			if data.RuleID != c.rule || data.Evidence[c.evidence] == nil || len(data.Ops) == 0 || data.RunID == 0 {
				t.Fatalf("%+v", data)
			}
		})
		t.Run(c.rule+" dry-run", func(t *testing.T) {
			logs, acted := ruleJob(t, c.rule, c.job, "dry-run", c.seed(t))
			if !strings.Contains(logs, `msg="rule run" rule=`+c.rule+` mode=dry-run`) || !strings.Contains(logs, "counts=map[would-act:1]") ||
				strings.Contains(logs, "rule acted") || len(acted) != 0 {
				t.Fatalf("log:\n%s\nacted %+v", logs, acted)
			}
		})
	}
}
