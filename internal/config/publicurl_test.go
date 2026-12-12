// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package config

import "testing"

func TestPublicURLShape(t *testing.T) {
	for _, bad := range []string{"example.invalid", "/lootarr", "ftp://example.invalid", "https://", "https://user@example.invalid",
		"https://example.invalid/?a=1", "https://example.invalid/?", "https://example.invalid/#x", "https://example.invalid/#", "https://example.invalid/a b", "http://exa mple.invalid"} {
		if checkPublicURL(bad) == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	for _, good := range []string{"", "https://lootarr.example.invalid", "http://example.invalid:8090/lootarr/", "HTTPS://example.invalid"} {
		if err := checkPublicURL(good); err != nil {
			t.Errorf("%q: %v", good, err)
		}
	}
}

func TestPublicURLIsEmptyByDefaultAndLosesItsTrailingSlash(t *testing.T) {
	if c := mustLoad(t, inputs(nil, nil, nil)); c.Server.PublicURL != "" {
		t.Fatalf("default %q", c.Server.PublicURL)
	}
	c := mustLoad(t, inputs(nil, []string{"LOOTARR_SERVER_PUBLICURL=https://example.invalid/lootarr/"}, nil))
	if c.Server.PublicURL != "https://example.invalid/lootarr" {
		t.Fatalf("got %q", c.Server.PublicURL)
	}
	c = mustLoad(t, inputs([]string{"--server.publicUrl=http://example.invalid:8090"}, nil, nil))
	if c.Server.PublicURL != "http://example.invalid:8090" {
		t.Fatalf("got %q", c.Server.PublicURL)
	}
	if _, err := Load(inputs([]string{"--server.publicUrl=example.invalid"}, nil, nil), testRegistry(t)); err == nil {
		t.Fatal("a bare host accepted")
	}
}
