// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"cmp"
	"context"
	"strings"

	"github.com/jrand0m/lootarr/internal/health"
	"github.com/jrand0m/lootarr/internal/instances"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/queue"
)

// testInstances self-tests every instance, then checks the download
// clients' own settings.
func (a *App) testInstances(ctx context.Context) error {
	err := a.Instances.TestAll(ctx)
	a.checkClientSetup(ctx)
	return err
}

// checkClientSetup records, per download client that can report its
// settings, a warning when they put lootarr's downloads at risk. A client
// that cannot be read is skipped: its own health says why.
func (a *App) checkClientSetup(ctx context.Context) {
	roots := a.rootPaths()
	for _, n := range instances.Of[plugin.Downloader](a.Instances, plugin.KindDownloader) {
		sr, ok := plugin.As[plugin.SetupReader](n.Impl)
		if !ok {
			continue
		}
		if cs, err := sr.Setup(ctx); err == nil {
			a.d.Health.Report(queue.SetupRef(n.Key), setupObservation(queue.SetupWarnings(cmp.Or(n.Name, string(n.Key)), cs, roots)))
		}
	}
}

func setupObservation(warnings []string) health.Observation {
	if len(warnings) == 0 {
		return health.Observation{OK: true}
	}
	return health.Observation{Class: health.ClassSetup, Message: strings.Join(warnings, "; ")}
}
