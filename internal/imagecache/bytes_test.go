// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package imagecache

import (
	"bytes"
	"image"
	"net/http"
	"testing"
)

func TestBytesReadsTheStoredImage(t *testing.T) {
	e := newEnv(t, nil)
	e.poster("https://img.example/p.jpg", noisy(1000, 1500, 1))
	b, err := e.cache.Bytes(ctx, RolePoster, "https://img.example/p.jpg")
	if err != nil {
		t.Fatal(err)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width != 600 {
		t.Fatalf("%+v %v", cfg, err)
	}
	if _, err := e.cache.Bytes(ctx, RolePoster, "ftp://img.example/p.jpg"); err == nil {
		t.Error("an origin that cannot be fetched must fail")
	}
}

func TestBytesWithTheCacheOff(t *testing.T) {
	e := newEnv(t, func(d *Deps) { d.Settings.Enabled = false })
	e.doer.set("https://img.example/c.jpg", reply{status: http.StatusOK, body: jpegBytes(t, noisy(300, 300, 3), 90)})
	b, err := e.cache.Bytes(ctx, RolePoster, "https://img.example/c.jpg")
	if err != nil || len(b) == 0 {
		t.Fatalf("%d %v", len(b), err)
	}
}
