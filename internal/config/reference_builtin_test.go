// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package config_test

import (
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/plugin"

	_ "github.com/jrand0m/lootarr/internal/plugins" // every built-in plugin
)

// Every setting of the shipped schema, plugins included, has an explanation.
func TestEverySettingIsExplained(t *testing.T) {
	ref := config.NewSchema(plugin.Default).Reference()
	if missing := ref.MissingDocs(); len(missing) > 0 {
		t.Fatalf("settings without a Doc (add one sentence: what it does and when to change it):\n  %s",
			strings.Join(missing, "\n  "))
	}
	if len(ref.Rows) < 20 || len(ref.Plugins) == 0 {
		t.Fatalf("reference too small: %d rows, %d plugins", len(ref.Rows), len(ref.Plugins))
	}
}
