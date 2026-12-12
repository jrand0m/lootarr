// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/testkit"
)

// latestApply reads the newest config apply event from History.
func latestApply(k *kernel) (domain.EventType, domain.ConfigApply) {
	var e domain.ConfigApply
	got, ok, err := k.store.History().Latest(context.Background(), domain.EvConfigApplied, domain.EvConfigApplyFailed)
	if err != nil || !ok || got.Event.Actor != "system" {
		return "", e
	}
	b, _ := json.Marshal(got.Event.Data)
	_ = json.Unmarshal(b, &e)
	return got.Event.Type, e
}

// lastApply waits for the newest config apply event to match want.
func lastApply(t *testing.T, k *kernel, want func(domain.ConfigApply) bool) (domain.EventType, domain.ConfigApply) {
	t.Helper()
	var e domain.ConfigApply
	var typ domain.EventType
	testkit.Eventually(t, 2*time.Second, "config apply recorded", func() bool {
		typ, e = latestApply(k)
		return want(e)
	})
	return typ, e
}

func reason(r string) func(domain.ConfigApply) bool {
	return func(e domain.ConfigApply) bool { return e.Reason == r }
}

func TestConfigAppliesAreLoggedAndRecordedInHistory(t *testing.T) {
	dir := t.TempDir()
	c := parse([]string{"--data.dir=" + dir}, nil, &bytes.Buffer{}, &bytes.Buffer{})
	cfg, _ := c.load()
	var logs bytes.Buffer
	k, err := startKernel(context.Background(), cfg, newLogger(cli{stderr: &logs}, "info"), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer k.close()
	typ, e := lastApply(t, k, reason("start"))
	if typ != domain.EvConfigApplied || e.Reason != "start" || e.Source != "args" || !strings.Contains(logs.String(), "config applied") ||
		!strings.Contains(logs.String(), `"source":"args"`) {
		t.Fatalf("start: %s %+v\n%s", typ, e, logs.String())
	}

	k.onConfigChange(config.Change{Err: errors.New("bad key")})
	typ, e = lastApply(t, k, reason("invalid"))
	if typ != domain.EvConfigApplyFailed || e.Reason != "invalid" || e.Error != "bad key" || !strings.Contains(logs.String(), "config file invalid") {
		t.Fatalf("invalid: %s %+v\n%s", typ, e, logs.String())
	}
	if k.cfg.Load() != cfg {
		t.Fatal("an invalid file replaced the config")
	}

	k.onConfigChange(config.Change{Missing: true})
	typ, e = lastApply(t, k, reason("missing"))
	if typ != domain.EvConfigApplyFailed || e.Reason != "missing" || !strings.Contains(logs.String(), "config file missing") {
		t.Fatalf("missing: %s %+v", typ, e)
	}

	k.onConfigChange(config.Change{Config: cfg, Live: []string{"naming"}})
	lastApply(t, k, reason("file-changed"))
	if strings.Contains(logs.String(), "restart lootarr") || strings.Contains(logs.String(), "record config apply") {
		t.Fatalf("a live-only change asked for a restart or failed to record:\n%s", logs.String())
	}

	k.onConfigChange(config.Change{Config: cfg, Live: []string{"naming"}, Bootstrap: []string{"log"}})
	if !strings.Contains(logs.String(), "restart lootarr") {
		t.Fatalf("a bootstrap change did not ask for a restart:\n%s", logs.String())
	}
	typ, e = lastApply(t, k, func(e domain.ConfigApply) bool { return len(e.Bootstrap) > 0 })
	if typ != domain.EvConfigApplied || e.Reason != "file-changed" || !reflect.DeepEqual(e.Live, []string{"naming"}) ||
		!reflect.DeepEqual(e.Bootstrap, []string{"log"}) || !strings.Contains(logs.String(), "config file changed") {
		t.Fatalf("changed: %s %+v", typ, e)
	}
}
