// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package trubadurcamp

import (
	"net/http"
	"testing"

	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/plugin/conformance"
	"github.com/jrand0m/lootarr/internal/plugins/sourcekit"
)

func TestManifestAndSettings(t *testing.T) {
	reg, ok := plugin.Default.Get(ID)
	if !ok {
		t.Fatal("not registered")
	}
	conformance.Manifest(t, reg.Manifest, plugin.KindSource)
	env := conformance.Env(http.DefaultClient)
	if _, err := New(plugin.Instance{Settings: plugin.Settings{"baseUrl": "nope"}, Env: env}); err == nil {
		t.Fatal("bad address accepted")
	}
	if _, err := New(plugin.Instance{Settings: plugin.Settings{"baseUrl": "http://x.invalid"}, Env: env}); err == nil {
		t.Fatal("download folder is required")
	}
	p, err := New(plugin.Instance{Key: "camp", Settings: plugin.Settings{"baseUrl": "http://x.invalid", "downloadDir": t.TempDir(),
		"identity": "abc"}, Env: env})
	if err != nil {
		t.Fatal(err)
	}
	src := p.(*sourcekit.Source)
	_ = src.Close()
	if cookie("") != "" || cookie("abc") != "identity=abc" {
		t.Fatal("cookie")
	}
}
