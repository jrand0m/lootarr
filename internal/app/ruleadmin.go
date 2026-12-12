// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/importer"
	"github.com/jrand0m/lootarr/internal/overlimits"
	"github.com/jrand0m/lootarr/internal/rotator"
	"github.com/jrand0m/lootarr/internal/ruleadmin"
)

// newRuleAdmin lets people see and tune the rules; a mode chosen there is
// applied through the same reload as a migration's.
func (a *App) newRuleAdmin() *ruleadmin.Admin {
	return ruleadmin.New(ruleadmin.Deps{Runner: a.Rules, Overrides: a.d.Store.ModeOverrides(), Config: func() *config.Config { return a.d.Config() },
		Jobs: a.d.Jobs, Schedules: map[string]string{importer.RuleRecyclePurge: PurgeJob, rotator.RuleDeadRelease: rotator.DeadJob,
			overlimits.RuleID: OverLimitsJob},
		Reload: a.ReloadOverrides, Log: a.d.Log})
}
