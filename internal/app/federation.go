// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"context"
	"net/http"
	"sync"

	"github.com/jrand0m/lootarr/internal/api"
	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation"
	"github.com/jrand0m/lootarr/internal/guard"
	"github.com/jrand0m/lootarr/internal/rootfolders"
	"github.com/jrand0m/lootarr/internal/scheduler"
	"github.com/jrand0m/lootarr/internal/tv"
)

// The federation's wiring: the service runs only while federation.enabled
// is set; turning it on or off, changing the node id or the mode restarts
// it; peers, tokens, kinds and intervals apply live.

// fedRuntime holds the running federation service, if any.
type fedRuntime struct {
	mu       sync.Mutex
	svc      *federation.Service
	node     string
	mode     string
	cancel   context.CancelFunc // ends the event subscription
	jobAdded bool
}

func (f *fedRuntime) current() *federation.Service {
	return guard.Read(&f.mu, func() *federation.Service { return f.svc })
}

func (f *fedRuntime) running() bool { return f.current() != nil }

// deferred is automation's Deferred: movies waiting in the federation's
// search queue.
func (f *fedRuntime) deferred(ctx context.Context, item domain.ItemRef) bool {
	svc := f.current()
	return svc != nil && svc.Deferred(ctx, item)
}

// sync is the federation.sync job.
func (f *fedRuntime) sync(ctx context.Context) error {
	if svc := f.current(); svc != nil {
		return svc.SyncAll(ctx)
	}
	return nil
}

// serve is the peer API; 404 while federation is off.
func (f *fedRuntime) serve(w http.ResponseWriter, r *http.Request, _ api.KeyScope) {
	svc := f.current()
	if svc == nil {
		http.NotFound(w, r)
		return
	}
	svc.Handler().ServeHTTP(w, r)
}

// mountFederation registers the peer API, which does its own
// authentication, and the owner's federation API.
func (a *App) mountFederation(m api.Mounter) {
	if sm, ok := m.(api.ScopedMounter); ok {
		sm.HandleScoped("/federation/v1/", a.fed.serve)
	}
	federation.UI{Current: a.fed.current, Config: func() config.Federation { return a.d.Config().Federation }}.Mount(m)
}

// applyFederation starts, stops or restarts the federation for cfg.
func (a *App) applyFederation(ctx context.Context, cfg *config.Config) {
	f := &a.fed
	f.mu.Lock()
	defer f.mu.Unlock()
	want := cfg.Federation
	if f.svc != nil && (!want.Enabled || want.Node.ID != f.node || want.Mode != f.mode) {
		a.stopFederation()
	}
	if want.Enabled && f.svc == nil {
		a.startFederation(ctx, want)
	} else if f.svc != nil {
		f.svc.Reconfigured(ctx)
	}
	if f.jobAdded {
		a.warn("federation sync job", a.d.Jobs.SetEnabled(federation.SyncJob, f.svc != nil))
		a.warn("federation sync interval", a.d.Jobs.SetInterval(federation.SyncJob, want.SyncInterval))
	}
}

// startFederation builds and starts the service (lock held).
func (a *App) startFederation(ctx context.Context, cfg config.Federation) {
	svc := federation.New(a.federationDeps())
	if err := svc.Start(ctx); err != nil {
		a.d.Log.Warn("federation not started", "err", err)
		return
	}
	f := &a.fed
	f.svc, f.node, f.mode = svc, cfg.Node.ID, cfg.Mode
	f.cancel = a.listenFederation(ctx, svc)
	if !f.jobAdded {
		err := a.d.Jobs.Register(ctx, scheduler.Job{Name: federation.SyncJob, Interval: cfg.SyncInterval, Run: f.sync})
		a.warn("register federation sync", err)
		f.jobAdded = err == nil
	}
}

// stopFederation ends the subscription and the service (lock held).
func (a *App) stopFederation() {
	f := &a.fed
	f.cancel()
	f.svc.Stop()
	f.svc, f.cancel = nil, nil
}

// closeFederation stops the service at shutdown.
func (a *App) closeFederation() {
	a.fed.mu.Lock()
	defer a.fed.mu.Unlock()
	if a.fed.svc != nil {
		a.stopFederation()
	}
}

// lostSince is true when the subscription's drop count grew past the one seen.
func lostSince(seen, now int64) bool { return now > seen }

// listenFederation delivers item events to svc in order and asks for a
// reconcile scan when the subscription lost events.
func (a *App) listenFederation(ctx context.Context, svc *federation.Service) context.CancelFunc {
	ctx, cancel := context.WithCancel(ctx)
	sub := a.d.Bus.Subscribe(256, typeIn(domain.EvItemAdded, domain.EvItemUpdated, domain.EvItemDeleted, domain.EvMigrationComplete,
		domain.EvImportCompleted, domain.EvSearchCompleted))
	a.goRun(func() {
		defer sub.Close()
		var dropped int64
		for {
			ev, err := sub.Next(ctx)
			if err != nil {
				return
			}
			svc.OnEvent(ctx, ev)
			svc.OnQueueEvent(ctx, ev)
			if n := sub.Dropped(); lostSince(dropped, n) {
				dropped = n
				svc.OnDropped(ctx)
			}
		}
	})
	return cancel
}

func (a *App) warn(what string, err error) {
	if err != nil {
		a.d.Log.Warn(what, "err", err)
	}
}

func (a *App) federationDeps() federation.Deps {
	return federation.Deps{Config: func() config.Federation { return a.d.Config().Federation }, Store: a.d.Store.Federation(),
		Bus: a.d.Bus, Health: a.d.Health, HTTP: func(peer string) federation.Doer { return a.d.HTTP.For(federation.PeerRef(peer)) },
		Movies: a.Movies, TV: fedTV{a.TV, a}, Music: a.Music, Profiles: fedProfiles{a}, Modes: a.mode, Search: fedSearch{a}, Log: a.d.Log,
		Indexers: a.fedIndexersOf(), Queue: fedQueue{a}, Library: fedLibrary{a}, Searches: a.d.Store.Searches(), Roots: a.kindRoots,
		Rules: a.Rules, FreeSpace: rootfolders.FreeSpace,
		Storage: a.away, Confirm: a.Storage.Confirm, ReturnedAt: a.Storage.ReturnedAt}
}

// fedTV adds the seasons read to the TV service.
type fedTV struct {
	*tv.Service
	a *App
}

func (t fedTV) Seasons(ctx context.Context, seriesID int64) ([]domain.Season, error) {
	return t.a.d.Store.TV().Seasons(ctx, seriesID)
}

// fedProfiles answers from the quality profiles of each kind.
type fedProfiles struct{ a *App }

func (p fedProfiles) Known(kind domain.MediaKind, key string) bool {
	_, err := p.a.Profiles.Profile(context.Background(), key, kind)
	return err == nil
}

func (p fedProfiles) Default(kind domain.MediaKind) string { return p.a.defaultProfile(kind)() }

// fedSearch runs the kinds' automatic searches for the federation.
type fedSearch struct{ a *App }

func (s fedSearch) Search(ctx context.Context, item domain.ItemRef) error {
	switch item.Kind {
	case domain.KindMovie:
		s.a.Automation.Request(ctx, item.ID)
	case domain.KindTV:
		_, err := s.a.TVAuto.SearchSeries(ctx, item.ID, domain.OriginAutomatic)
		return err
	case domain.KindMusic:
		_, err := s.a.MusicAuto.SearchArtist(ctx, item.ID, domain.OriginAutomatic)
		return err
	}
	return nil
}

// mcpFederation answers get_federation_status: the running service's read
// model, or the off state while the federation is off.
type mcpFederation struct{ a *App }

func (m mcpFederation) Status(ctx context.Context) (federation.Status, error) {
	if svc := m.a.fed.current(); svc != nil {
		return svc.Status(ctx)
	}
	return federation.OffStatus(m.a.d.Config().Federation), nil
}

func (m mcpFederation) Transfers(ctx context.Context) ([]federation.TransferView, error) {
	if svc := m.a.fed.current(); svc != nil {
		return svc.Transfers(ctx)
	}
	return nil, nil
}

func (m mcpFederation) Offers(ctx context.Context) ([]federation.OfferView, error) {
	if svc := m.a.fed.current(); svc != nil {
		return svc.Offers(ctx)
	}
	return nil, nil
}
