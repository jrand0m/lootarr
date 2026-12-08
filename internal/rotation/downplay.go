// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package rotation

import (
	"cmp"
	"slices"
	"time"
)

// DownplayThreshold is the default rate under which a running download
// counts as stalled for a downplay (B/s).
const DownplayThreshold = 500 * 1024

// DownplayPlan is what a downplay does to one client's queue: Down goes to
// the bottom (in this order), Up to the top (first = top). Records are the
// updated records of the downloads moved.
type DownplayPlan struct {
	Down    []int64
	Up      []int64
	Records []Record
}

// Downplay sends the downloads that hold an active slot below threshold
// (B/s) to a wait, and promotes as many downloads waiting in the client
// queue, first in line first, to main. A download in its first trial
// minutes is still connecting and keeps its slot; one in a wait is never
// promoted; a prioritised download is never sent away.
func Downplay(now time.Time, threshold int64, cands []Candidate) DownplayPlan {
	down := pick(cands, func(c Candidate) bool {
		return c.Running && !c.pinned() && c.Speed < threshold && !inTrial(c, now)
	})
	up := pick(cands, func(c Candidate) bool { return !c.Running && c.QueuePos > 0 && !c.WaitUntil.After(now) })
	up = up[:min(len(up), len(down))]
	var p DownplayPlan
	for _, c := range down {
		c.Trials++
		c.Phase, c.WaitUntil, c.SeedsAtTrial, c.DownplayedAt = Waiting, now.Add(WaitFor(c.Trials)), c.Swarm, now
		p.Down, p.Records = append(p.Down, c.DownloadID), append(p.Records, c.Record)
	}
	for _, c := range up {
		c.Phase, c.TrialStart, c.TrialBytes, c.SeedsAtTrial = Main, now, c.Downloaded, c.Swarm
		c.WaitUntil, c.DownplayedAt = time.Time{}, time.Time{}
		p.Up, p.Records = append(p.Up, c.DownloadID), append(p.Records, c.Record)
	}
	return p
}

// inTrial: promoted or trialled less than a trial's length ago.
func inTrial(c Candidate, now time.Time) bool {
	return c.Phase != Waiting && now.Sub(c.TrialStart) < Trial
}

// pick lists the matching candidates in client queue order.
func pick(cands []Candidate, match func(Candidate) bool) []Candidate {
	var out []Candidate
	for _, c := range cands {
		if match(c) {
			out = append(out, c)
		}
	}
	slices.SortStableFunc(out, func(a, b Candidate) int { return cmp.Compare(a.QueuePos, b.QueuePos) })
	return out
}
