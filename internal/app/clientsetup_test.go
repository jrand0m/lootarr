// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/events"
	"github.com/jrand0m/lootarr/internal/health"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/queue"
	"github.com/jrand0m/lootarr/internal/scheduler"
	"github.com/jrand0m/lootarr/internal/testkit"
)

// setupClient is a downloader that reports its own settings.
type setupClient struct {
	everything
	cs *plugin.ClientSetup
}

func (c setupClient) Setup(context.Context) (plugin.ClientSetup, error) { return *c.cs, nil }

func TestInstanceTestsWarnAboutRiskyDownloadClientSettings(t *testing.T) {
	ctx := t.Context()
	cs := &plugin.ClientSetup{RemovesAtLimit: "ratio 2", SavePaths: []string{"/tv/incoming"}}
	reg := registry()
	reg.Unregister("xdownloader")
	reg.MustRegister(plugin.Registration{Manifest: plugin.Manifest{ID: "xdownloader", Kind: plugin.KindDownloader, APIVersion: plugin.APIVersion},
		New: func(plugin.Instance) (any, error) { return setupClient{cs: cs}, nil }})
	bus := events.New()
	defer bus.Close()
	hr := health.New(bus, nil, nil)
	cfg := testConfig(t.TempDir())
	a, err := New(ctx, Deps{Config: func() *config.Config { return cfg }, Store: testkit.Store(t), Bus: bus, Health: hr,
		Jobs: scheduler.New(scheduler.Options{}), HTTP: httpFor{}, Plugins: reg, UIClients: func() int { return 0 },
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.testInstances(ctx); err != nil {
		t.Fatal(err)
	}
	h, ok := hr.Get(queue.SetupRef("a"))
	if !ok || h.Status != domain.HealthDegraded || !strings.HasPrefix(h.LastErrorMessage, "a removes") || !strings.Contains(h.LastErrorMessage, "ratio 2") || !strings.Contains(h.LastErrorMessage, "/tv/incoming") {
		t.Fatalf("settings warning: %+v", h)
	}
	*cs = plugin.ClientSetup{SavePaths: []string{"/downloads"}}
	if err := a.testInstances(ctx); err != nil {
		t.Fatal(err)
	}
	if h, _ := hr.Get(queue.SetupRef("a")); h.Status != domain.HealthOK {
		t.Fatalf("fixed settings clear the warning: %+v", h)
	}
}
