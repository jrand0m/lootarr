// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package config

import "testing"

// Only LOOTARR_ variables configure lootarr; the previous project prefix is
// an unrelated variable and has no effect.
func TestEnvPrefixIsLootarrOnly(t *testing.T) {
	c := mustLoad(t, inputs(nil, []string{"LOOTARR_SERVER_ADDRESS=:9000"}, nil))
	if c.Server.Address != ":9000" || c.Source.Kind != SourceEnv {
		t.Fatalf("LOOTARR_SERVER_ADDRESS not read: %q from %s", c.Server.Address, c.Source.Kind)
	}
	previous := "COR" + "SARR_"
	c = mustLoad(t, inputs(nil, []string{previous + "SERVER_ADDRESS=:9000", previous + "CONFIGFILE=/etc/x.yml"}, nil))
	if c.Server.Address != ":8090" || c.Source.Kind != SourceDefaults {
		t.Fatalf("old prefix read: %q from %s", c.Server.Address, c.Source.Kind)
	}
}

func TestSecretEnvUsesThePrefix(t *testing.T) {
	if got := SecretEnv("prowlarr", "home", "apiKey"); got != "LOOTARR_SECRET_PROWLARR_HOME_APIKEY" {
		t.Fatalf("SecretEnv = %q", got)
	}
}
