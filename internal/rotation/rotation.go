// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package rotation decides which downloads hold a download client's active
// slots. A band of slots is split into main slots, for downloads proven to
// deliver, and probe slots, which keep trying waiting downloads (the most
// promising first) for a short trial. A download whose trial ends below the
// floor rate waits longer after every failed trial; one that delivers takes a
// main slot. The package is pure: the caller measures, persists and applies.
package rotation

import (
	"cmp"
	"math"
	"slices"
	"time"
)

// Phase is where a download stands in the rotation.
type Phase string

// Phases.
const (
	Waiting Phase = "waiting"
	Probe   Phase = "probe"
	Main    Phase = "main"
)

// Tuning.
const (
	// Floor is the rate a download must reach to count as delivering (B/s).
	Floor = 2048.0
	// Trial is how long a probe runs before it is judged.
	Trial = 10 * time.Minute
	// MagnetTrial is the trial of a download still fetching its metadata.
	MagnetTrial = 20 * time.Minute
	// MainGrace is how long a main download may stay below the floor.
	MainGrace = 15 * time.Minute
	// MaxGap is the longest gap between readings that still measures a rate
	// (longer gaps, e.g. a restart, only re-anchor the reading).
	MaxGap = 5 * time.Minute
	// MaxWait caps the wait between trials.
	MaxWait = 24 * time.Hour
	// DeadTrials, DeadAfter and ScrapeFresh decide when a release is dead.
	DeadTrials  = 4
	DeadAfter   = 48 * time.Hour
	ScrapeFresh = 2 * time.Hour

	defaultBand  = 10
	defaultShare = 0.1
	smoothing    = 0.3
	perSeeder    = 25 * 1024.0
	maxGuess     = 5 * 1024 * 1024.0
	noSeedGuess  = 1024.0
	unknownSize  = int64(1) << 30
)

// Change reasons.
const (
	ReasonTrial     = "trial"
	ReasonProven    = "proven fast in its trial"
	ReasonSlowTrial = "slow trial"
	ReasonStalled   = "no progress"
	ReasonParked    = "parked for a probe"
	ReasonResumed   = "proven fast earlier"
	ReasonPinned    = "prioritised"
)

// Config sizes the band.
type Config struct {
	Band       int     // slots the client downloads at once
	ProbeShare float64 // part of the band kept for trials
}

// Slots splits the band into main and probe slots: at least one probe.
func (c Config) Slots() (main, probe int) {
	band := cmp.Or(c.Band, defaultBand)
	share := cmp.Or(c.ProbeShare, defaultShare)
	probe = min(max(1, int(math.Round(float64(band)*share))), band)
	return band - probe, probe
}

// Record is the persisted rotation state of one download.
type Record struct {
	DownloadID   int64
	Phase        Phase
	Trials       int       // failed trials and stalls
	TrialStart   time.Time // start of the current trial, or of the main phase
	TrialBytes   int64
	Rate         float64 // smoothed bytes per second while running
	Measured     bool
	LastBytes    int64
	LastSeen     time.Time
	FirstSeen    time.Time
	ProgressAt   time.Time
	WaitUntil    time.Time
	SeedsAtTrial int
	ScrapeSeeds  int
	ScrapePeers  int
	ScrapedAt    time.Time // last scrape attempt; 0 seeders when no tracker answered
	DownplayedAt time.Time // when the user downplayed it; cleared on its next phase change
}

// Live is what the client reports now.
type Live struct {
	Size       int64 // 0 while the metadata is unknown
	Downloaded int64
	Seeders    int  // connected seeders
	Swarm      int  // best known seeder count of the whole swarm
	Running    bool // the client is working on it (not queued, not paused)
	QueuePos   int
	Speed      int64 // the client's current download rate (B/s)
}

// Candidate is one download with its record and live state. Pinned is
// when the owner prioritised it (zero = not prioritised): a pinned download
// is always main, never judged, demoted, parked or sent to a wait, and leads
// the order, the latest pin first.
type Candidate struct {
	Record
	Live
	Pinned time.Time
}

func (c Candidate) pinned() bool { return !c.Pinned.IsZero() }

// Change is one phase change with its reason.
type Change struct {
	DownloadID int64
	From, To   Phase
	Reason     string
	Rate       float64
}

// Result is a tick's plan: every record (updated), the changes, and the
// order to put on top of the client queue (first = top).
type Result struct {
	Records []Record
	Changes []Change
	Order   []int64
	Bottom  []int64 // downloads sent away with a wait: to the bottom of the queue
}

// Observe folds one client reading into the record: the smoothed rate while
// running, the last time bytes grew, and when the download was first seen.
func Observe(r Record, l Live, now time.Time) Record {
	if r.FirstSeen.IsZero() {
		r.FirstSeen = now
	}
	dt := now.Sub(r.LastSeen).Seconds()
	seen := !r.LastSeen.IsZero()
	if seen && l.Downloaded > r.LastBytes {
		r.ProgressAt = now
	}
	if seen && dt > 0 && dt <= MaxGap.Seconds() && l.Running {
		r.Rate, r.Measured = smooth(r, float64(l.Downloaded-r.LastBytes)/dt), true
	}
	r.LastBytes, r.LastSeen = l.Downloaded, now
	return r
}

// Restart begins the running trial again when the download's storage was away
// during it (back is when it returned): a paused download proves nothing.
func Restart(r Record, l Live, back, now time.Time) Record {
	if back.After(r.TrialStart) {
		r.TrialStart, r.TrialBytes = now, l.Downloaded
	}
	return r
}

func smooth(r Record, inst float64) float64 {
	if !r.Measured {
		return inst
	}
	return (1-smoothing)*r.Rate + smoothing*inst
}

// ExpectedRate is the measured rate, or a guess from the swarm's seeders.
func ExpectedRate(c Candidate) float64 {
	if c.Measured {
		return max(c.Rate, 1)
	}
	if c.Swarm <= 0 {
		return noSeedGuess
	}
	return min(float64(c.Swarm)*perSeeder, maxGuess)
}

// Left is the bytes still to fetch; unknown metadata counts as 1 GiB.
func Left(l Live) int64 {
	if l.Size == 0 {
		return unknownSize
	}
	return max(l.Size-l.Downloaded, 0)
}

// ETA is the expected time to finish in seconds.
func ETA(c Candidate) float64 { return float64(Left(c.Live)) / ExpectedRate(c) }

// WaitFor is the wait after the given number of failed trials: 1, 2, 4, 8,
// 16 hours, then 24.
func WaitFor(trials int) time.Duration {
	n := max(trials, 1) - 1
	if n >= 5 {
		return MaxWait
	}
	return time.Hour << n
}

// Dead reports a waiting download that failed enough trials, has not
// progressed for DeadAfter and whose fresh scrape and connections show no
// seeder.
func Dead(c Candidate, now time.Time) bool {
	fresh := !c.ScrapedAt.IsZero() && now.Sub(c.ScrapedAt) <= ScrapeFresh
	return c.Phase == Waiting && c.Trials >= DeadTrials && now.Sub(lastLife(c.Record)) >= DeadAfter &&
		fresh && c.ScrapeSeeds == 0 && c.Seeders == 0
}

func lastLife(r Record) time.Time {
	if r.ProgressAt.IsZero() {
		return r.FirstSeen
	}
	return r.ProgressAt
}

// Plan decides the tick: judge finished trials, demote stalled main
// downloads, make room for probes, fill main with downloads proven fast, fill
// the probe slots with the most promising eligible downloads, and give
// slots nobody can use for a trial to the next proven downloads.
func Plan(now time.Time, cfg Config, cands []Candidate) Result {
	p := &planner{now: now, cands: slices.Clone(cands)}
	mainQuota, probeQuota := cfg.Slots()
	band := mainQuota + probeQuota
	p.holdPinned()
	p.holdIdle()
	p.judgeTrials()
	p.demoteStalled()
	// mains give way only to waiting candidates and only down to their own
	// quota: extra trials using free main slots never push a main out, or the
	// main fill would take it straight back
	waiting := p.countIf(func(c Candidate) bool { return c.Phase == Waiting && p.probeable(c) })
	p.park(max(band-p.count(Probe)-waiting, mainQuota))
	p.fill(mainQuota-p.count(Main), p.proven, Main, ReasonResumed)
	p.fill(band-p.count(Main)-p.count(Probe), p.probeable, Probe, ReasonTrial)
	p.fill(band-p.count(Main)-p.count(Probe), p.proven, Main, ReasonResumed)
	return p.result()
}

type planner struct {
	now     time.Time
	cands   []Candidate
	changes []Change
	bottom  []int64
}

func (p *planner) set(c *Candidate, to Phase, reason string) {
	p.changes = append(p.changes, Change{DownloadID: c.DownloadID, From: c.Phase, To: to, Reason: reason, Rate: c.Rate})
	c.Phase, c.DownplayedAt = to, time.Time{}
}

// holdPinned makes every pinned download main with no wait, its main clock
// restarting every tick: once unpinned it is a main with a fresh clock.
func (p *planner) holdPinned() {
	for i := range p.cands {
		c := &p.cands[i]
		if !c.pinned() {
			continue
		}
		c.WaitUntil, c.TrialStart, c.TrialBytes = time.Time{}, p.now, c.Downloaded
		if c.Phase != Main {
			p.set(c, Main, ReasonPinned)
		}
	}
}

func (p *planner) judgeTrials() {
	for i := range p.cands {
		c := &p.cands[i]
		if c.Phase == Probe && p.now.Sub(c.TrialStart) >= TrialOf(c.Live) {
			p.judge(c)
		}
	}
}

// TrialOf is how long a download is tried: MagnetTrial while its size is unknown.
func TrialOf(l Live) time.Duration {
	if l.Size == 0 {
		return MagnetTrial
	}
	return Trial
}

func (p *planner) judge(c *Candidate) {
	rate := float64(c.Downloaded-c.TrialBytes) / p.now.Sub(c.TrialStart).Seconds()
	if rate < Floor {
		p.wait(c, ReasonSlowTrial)
		return
	}
	c.Rate, c.Measured, c.ProgressAt, c.TrialStart = rate, true, p.now, p.now
	p.set(c, Main, ReasonProven)
}

func (p *planner) wait(c *Candidate, reason string) {
	c.Trials++
	c.WaitUntil, c.SeedsAtTrial = p.now.Add(WaitFor(c.Trials)), c.Swarm
	p.bottom = append(p.bottom, c.DownloadID)
	p.set(c, Waiting, reason)
}

// holdIdle restarts the trial of a probe the client is not running yet: a
// trial only counts while the client works on the download.
func (p *planner) holdIdle() {
	for i := range p.cands {
		c := &p.cands[i]
		if c.Phase == Probe && !c.Running {
			c.TrialStart, c.TrialBytes = p.now, c.Downloaded
		}
	}
}

func (p *planner) demoteStalled() {
	for i := range p.cands {
		c := &p.cands[i]
		if c.Phase == Main && !c.pinned() && c.Running && c.Rate < Floor && p.now.Sub(c.TrialStart) >= MainGrace {
			p.wait(c, ReasonStalled)
		}
	}
}

// park moves the main downloads beyond limit, longest to finish first, back
// to waiting without a wait.
func (p *planner) park(limit int) {
	mains := p.indexes(func(c Candidate) bool { return c.Phase == Main })
	for _, i := range mains[min(max(limit, 0), len(mains)):] {
		if !p.cands[i].pinned() {
			p.set(&p.cands[i], Waiting, ReasonParked)
		}
	}
}

// fill moves up to n eligible waiting downloads, shortest to finish first, to phase.
func (p *planner) fill(n int, eligible func(Candidate) bool, to Phase, reason string) {
	picks := p.indexes(func(c Candidate) bool { return c.Phase == Waiting && eligible(c) })
	for _, i := range picks[:min(max(n, 0), len(picks))] {
		c := &p.cands[i]
		c.TrialStart, c.TrialBytes, c.SeedsAtTrial = p.now, c.Downloaded, c.Swarm
		p.set(c, to, reason)
	}
}

// proven: delivered above the floor when last measured and not waiting.
func (p *planner) proven(c Candidate) bool {
	return c.Measured && c.Rate >= Floor && !c.WaitUntil.After(p.now)
}

// probeable: not proven, and its wait is over or its swarm grew by more
// than one seeder since its last trial (counts flicker between 0 and 1).
func (p *planner) probeable(c Candidate) bool {
	if c.Measured && c.Rate >= Floor {
		return false
	}
	return !c.WaitUntil.After(p.now) || c.Swarm > c.SeedsAtTrial+1
}

// indexes lists the matching candidates: the pinned first, latest pin
// first, then the shortest expected finish first.
func (p *planner) indexes(match func(Candidate) bool) []int {
	var out []int
	for i, c := range p.cands {
		if match(c) {
			out = append(out, i)
		}
	}
	slices.SortStableFunc(out, func(a, b int) int {
		ca, cb := p.cands[a], p.cands[b]
		return cmp.Or(cb.Pinned.Compare(ca.Pinned), cmp.Compare(ETA(ca), ETA(cb)))
	})
	return out
}

func (p *planner) count(ph Phase) int {
	return p.countIf(func(c Candidate) bool { return c.Phase == ph })
}

func (p *planner) countIf(match func(Candidate) bool) int {
	n := 0
	for _, c := range p.cands {
		if match(c) {
			n++
		}
	}
	return n
}

func (p *planner) result() Result {
	r := Result{Changes: p.changes, Bottom: p.bottom}
	for _, ph := range []Phase{Main, Probe} {
		for _, i := range p.indexes(func(c Candidate) bool { return c.Phase == ph }) {
			r.Order = append(r.Order, p.cands[i].DownloadID)
		}
	}
	for _, c := range p.cands {
		r.Records = append(r.Records, c.Record)
	}
	return r
}
