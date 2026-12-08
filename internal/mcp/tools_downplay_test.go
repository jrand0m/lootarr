// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package mcp

import (
	"context"
	"errors"
	"testing"

	"github.com/jrand0m/lootarr/internal/rotator"
)

type fakeDownplay struct {
	got rotator.DownplayRequest
	res rotator.DownplayResult
	err error
}

func (f *fakeDownplay) Downplay(_ context.Context, req rotator.DownplayRequest) (rotator.DownplayResult, error) {
	f.got = req
	return f.res, f.err
}

func TestDownplayStalled(t *testing.T) {
	h := newHarness(t)
	h.dp.res = rotator.DownplayResult{ThresholdKiB: 500, Downplayed: 2, Promoted: 1, Clients: []rotator.ClientDownplay{
		{Downloader: "qbit"}, {Downloader: "sab", Skipped: rotator.SkipNoQueue}}}
	out := h.ok(t, "downplay_stalled", nil, "downplayed 2, moved up 1 (below 500 KiB/s); skipped sab: no queue")
	if out.Data["downplayed"] != float64(2) || h.dp.got != (rotator.DownplayRequest{}) || out.Text != h.dp.res.Summary() {
		t.Fatalf("%v %+v", out.Data, h.dp.got)
	}
	h.dp.res = rotator.DownplayResult{DryRun: true, ThresholdKiB: 100}
	h.ok(t, "downplay_stalled", map[string]any{"dryRun": true, "thresholdKiB": 100}, "dry run: would downplay 0, move up 0 (below 100 KiB/s)")
	if h.dp.got != (rotator.DownplayRequest{DryRun: true, ThresholdKiB: 100}) {
		t.Fatalf("%+v", h.dp.got)
	}
	h.dp.err = rotator.ErrThreshold
	h.fails(t, "downplay_stalled", map[string]any{"thresholdKiB": -1}, "thresholdKiB:")
	h.dp.err = errors.New("boom")
	h.fails(t, "downplay_stalled", nil, "boom")
	tool := h.s.byName["downplay_stalled"]
	if !tool.Write || tool.Idempotent || tool.Destructive || tool.Output == nil {
		t.Fatalf("%+v", tool)
	}
	d := h.s.d
	d.Downplay = nil
	if New(d).byName["downplay_stalled"] != nil {
		t.Fatal("not wired: not listed")
	}
}
