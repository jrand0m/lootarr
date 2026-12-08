// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package mcp

import (
	"context"
	"errors"

	"github.com/jrand0m/lootarr/internal/rotator"
)

// Downplayer reorders the client queues: stalled downloads down, the next in
// line up (rotator.Service).
type Downplayer interface {
	Downplay(ctx context.Context, req rotator.DownplayRequest) (rotator.DownplayResult, error)
}

func (s *Service) downplayTools() []Tool {
	return wiredTools(s.d.Downplay != nil, Tool{Name: "downplay_stalled", Title: "Downplay stalled downloads", Write: true,
		Description: "In every download client with a queue: move lootarr's downloads that hold an active slot but download below the threshold (default 500 KiB/s, stalled and metadata-stuck ones included) to the bottom of the client queue, and move as many downloads next in line to the top. Downloads promoted in the last 10 minutes and downloads lootarr did not grab are never moved. dryRun only reports the plan.",
		Input: object(map[string]schema{"dryRun": boolean("Only report what would move."),
			"thresholdKiB": integer("Rate in KiB/s under which a running download counts as stalled (1–102400, default 500).")}),
		Run: bind(s.downplayStalled)})
}

func (s *Service) downplayStalled(ctx context.Context, in rotator.DownplayRequest) (Result, error) {
	res, err := s.d.Downplay.Downplay(ctx, in)
	if errors.Is(err, rotator.ErrThreshold) {
		return Result{}, invalidArg("thresholdKiB", err.Error())
	}
	if err != nil {
		return Result{}, err
	}
	return Result{Text: res.Summary(), Data: res}, nil
}
