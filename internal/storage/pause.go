// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package storage

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

const (
	// MaxTries is how often a paused download is resumed before it is let
	// go: one that stops again each time is stopped by its client.
	MaxTries = 3
	// ForgetAfter: a paused download its client has not listed for this
	// long is gone; a client that just started lists its downloads late.
	ForgetAfter = 7 * 24 * time.Hour
	// maxFailures in a row end one round with a client.
	maxFailures = 3
)

// Paused is a download lootarr paused because its storage was lost.
type Paused struct {
	Client domain.ObjectKey
	ID     string // lower case
	Name   string
	At     time.Time
	Tries  int // resumes sent
}

// Actions is what to do with one client's downloads.
type Actions struct {
	Pause  []plugin.Snapshot
	Resume []Paused
	Drop   []string // records that are done
}

// Plan compares a client's downloads with the records: a running download
// on lost storage is paused; one lootarr paused is resumed once nothing it
// needs is waited for. A download that was already stopped is never touched.
func Plan(list []plugin.Snapshot, mine map[string]Paused, lost, waits func(plugin.Snapshot) bool, now time.Time) Actions {
	var a Actions
	listed := map[string]bool{}
	for _, sn := range list {
		id := strings.ToLower(sn.DownloadID)
		listed[id] = true
		if rec, ours := mine[id]; lost(sn) {
			a.leave(sn, ours)
		} else if ours && !waits(sn) {
			a.goOn(sn, rec)
		}
	}
	for id, rec := range mine {
		if !listed[id] && now.Sub(rec.At) > ForgetAfter {
			a.Drop = append(a.Drop, id)
		}
	}
	return a
}

// leave pauses a download on lost storage; one that is stopped, or may be
// (the user's doing), stays as it is.
func (a *Actions) leave(sn plugin.Snapshot, ours bool) {
	if !stopped(sn) && (ours || !sn.PauseUnknown) {
		a.Pause = append(a.Pause, sn)
	}
}

// goOn resumes a download lootarr paused; one that runs already, or that
// stops again each time, is done.
func (a *Actions) goOn(sn plugin.Snapshot, rec Paused) {
	if !stopped(sn) || rec.Tries >= MaxTries {
		a.Drop = append(a.Drop, rec.ID)
		return
	}
	a.Resume = append(a.Resume, rec)
}

func stopped(sn plugin.Snapshot) bool { return sn.Paused || sn.SeedPhase == plugin.SeedStopped }

// pauses pauses and resumes in every client; a client that cannot be
// reached is tried again at the next check.
func (w *Watch) pauses(ctx context.Context) {
	clients := w.d.Clients()
	if !w.busy() {
		return
	}
	own, err := w.d.Own(ctx)
	if err != nil {
		w.warn("list downloads for the storage watch", err)
		return
	}
	for _, c := range clients {
		if pausable(c.Impl) {
			w.trouble(c.Key, w.settle(ctx, c, own[c.Key]))
		}
	}
	w.dropClients(ctx, clients)
}

// busy reports whether there is anything to pause or resume.
func (w *Watch) busy() bool {
	return w.pausedCount() > 0 || slices.ContainsFunc(w.list(), func(f watched) bool { return f.Lost() })
}

// pausable: lootarr's own fetchers have nothing to pause; they wait by
// themselves.
func pausable(dl plugin.Downloader) bool {
	return slices.ContainsFunc(dl.Protocols(), func(p domain.Protocol) bool { return p == domain.ProtoTorrent || p == domain.ProtoUsenet })
}

// settle brings one client's downloads in line.
func (w *Watch) settle(ctx context.Context, c Client, own map[string]Own) error {
	list, err := c.Impl.List(ctx, nil)
	if err != nil {
		return err
	}
	folders := w.list()
	touched := func(sn plugin.Snapshot, phase func(Folder) bool) bool {
		o, mine := own[strings.ToLower(sn.DownloadID)]
		return slices.ContainsFunc(folders, func(f watched) bool {
			return phase(f.Folder) && w.mayTouch(f, o, mine) && f.holds(sn, o)
		})
	}
	w.mu.RLock()
	a := Plan(list, w.paused[c.Key],
		func(sn plugin.Snapshot) bool { return touched(sn, Folder.Lost) },
		func(sn plugin.Snapshot) bool { return touched(sn, Folder.Waiting) }, w.d.Now())
	w.mu.RUnlock()
	for _, id := range a.Drop {
		w.release(ctx, c.Key, id)
	}
	return cmp.Or(w.pause(ctx, c, a.Pause), w.resume(ctx, c, a.Resume))
}

// holds reports whether a download needs the folder: it is saved there, or
// it is an unfinished one of a kind the folder serves.
func (w watched) holds(sn plugin.Snapshot, o Own) bool {
	return sn.SavePath != "" && Within(w.Path, sn.SavePath) || o.Unfinished && w.serves(o.Kind)
}

// mayTouch keeps lootarr's hands off kinds that are not active.
func (w *Watch) mayTouch(f watched, o Own, mine bool) bool {
	switch {
	case mine:
		return w.d.Active(o.Kind)
	case f.shared:
		return slices.ContainsFunc(domain.MediaKinds, w.d.Active)
	}
	return slices.ContainsFunc(f.kinds, w.d.Active)
}

// pause records each download before it pauses it: a crash in between costs
// one needless resume, never a download that stays paused for ever.
func (w *Watch) pause(ctx context.Context, c Client, list []plugin.Snapshot) error {
	return each(list, func(sn plugin.Snapshot) error {
		id := strings.ToLower(sn.DownloadID)
		if !w.IsPaused(c.Key, id) {
			if err := w.save(ctx, Paused{Client: c.Key, ID: id, Name: sn.Name, At: w.d.Now().UTC()}); err != nil {
				return err
			}
		}
		err := c.Impl.Pause(ctx, sn.DownloadID)
		if err == nil {
			w.d.Log.Info("download paused: its storage is away", "client", c.Key, "download", sn.Name, "folder", sn.SavePath)
		}
		return err
	})
}

func (w *Watch) resume(ctx context.Context, c Client, list []Paused) error {
	return each(list, func(p Paused) error {
		if err := c.Impl.Resume(ctx, p.ID); err != nil {
			return err
		}
		p.Tries++
		w.d.Log.Info("download resumed: its storage is back", "client", c.Key, "download", p.Name)
		return w.save(ctx, p)
	})
}

// each runs fn for every item and returns the first error; a few failures
// in a row end the round.
func each[T any](list []T, fn func(T) error) error {
	var first error
	failed := 0
	for _, x := range list {
		err := fn(x)
		if err == nil {
			failed = 0
			continue
		}
		if first == nil {
			first = err
		}
		if failed++; failed == maxFailures {
			break
		}
	}
	return first
}

// trouble logs a client's failure once until it changes.
func (w *Watch) trouble(client domain.ObjectKey, err error) {
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	if msg != w.failing[client] {
		w.failing[client] = msg
		w.warn("pause or resume downloads; trying again", err, "client", client)
	}
}

// dropClients forgets the downloads of clients that are no longer set up.
func (w *Watch) dropClients(ctx context.Context, clients []Client) {
	for _, p := range w.records() {
		if !slices.ContainsFunc(clients, func(c Client) bool { return c.Key == p.Client }) {
			w.release(ctx, p.Client, p.ID)
		}
	}
}

func (w *Watch) records() []Paused {
	w.mu.RLock()
	defer w.mu.RUnlock()
	var out []Paused
	for _, m := range w.paused {
		for _, p := range m {
			out = append(out, p)
		}
	}
	return out
}

func (w *Watch) pausedCount() int { return len(w.records()) }

func (w *Watch) save(ctx context.Context, p Paused) error {
	if err := w.d.Repo.SavePaused(ctx, p); err != nil {
		return err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.keep(p)
	return nil
}

// keep holds a record in memory; callers hold w.mu.
func (w *Watch) keep(p Paused) {
	if w.paused[p.Client] == nil {
		w.paused[p.Client] = map[string]Paused{}
	}
	w.paused[p.Client][p.ID] = p
}

// IsPaused reports whether lootarr paused the download itself.
func (w *Watch) IsPaused(client domain.ObjectKey, id string) bool {
	w.mu.RLock()
	defer w.mu.RUnlock()
	_, ok := w.paused[client][strings.ToLower(id)]
	return ok
}

// Release takes downloads of a client off the list, all of them when none is
// named, so they are not resumed: the user paused them.
func (w *Watch) Release(ctx context.Context, client domain.ObjectKey, ids ...string) {
	for _, p := range w.records() {
		if p.Client == client && (len(ids) == 0 || slices.ContainsFunc(ids, func(id string) bool { return strings.EqualFold(id, p.ID) })) {
			w.release(ctx, client, p.ID)
		}
	}
}

func (w *Watch) release(ctx context.Context, client domain.ObjectKey, id string) {
	if err := w.d.Repo.DeletePaused(ctx, client, id); err != nil {
		w.warn("forget a paused download", err, "client", client, "download", id)
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.paused[client], id)
}
