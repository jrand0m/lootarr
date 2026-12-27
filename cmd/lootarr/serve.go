// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"sync/atomic"
	"time"

	"github.com/jrand0m/lootarr/internal/api"
	"github.com/jrand0m/lootarr/internal/app"
	"github.com/jrand0m/lootarr/internal/backup"
	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/events"
	"github.com/jrand0m/lootarr/internal/health"
	"github.com/jrand0m/lootarr/internal/httpx"
	"github.com/jrand0m/lootarr/internal/logbook"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/preflight"
	"github.com/jrand0m/lootarr/internal/rootfolders"
	"github.com/jrand0m/lootarr/internal/scheduler"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/wasm"
	"github.com/jrand0m/lootarr/internal/web"
)

// ShutdownGrace bounds graceful shutdown.
const ShutdownGrace = 10 * time.Second

// HistoryRetention is the default History period.
const HistoryRetention = 365 * 24 * time.Hour

// kernel holds the running parts; new modules are wired in here.
type kernel struct {
	cfg    atomic.Pointer[config.Config]
	log    *slog.Logger
	store  *store.Store
	bus    *events.Bus
	health *health.Registry
	jobs   *scheduler.Scheduler
	http   *httpx.Client // shared outbound client for plugins (Env.HTTP)
	hub    *events.Hub   // SSE stream; its client count is the "UI connected" signal
	app    *app.App      // the media pipeline (instances, movies, queue, import, automation, notify)
	book   *logbook.Book // recent lines and the log file; nil when only stderr is logged
	backup *backup.Service
}

var configRef = domain.IntegrationRef{Type: "config", Key: "source"}

var logFileRef = domain.IntegrationRef{Type: "log", Key: "file"}

// serve runs until ctx ends; ready (tests) receives the listen address once
// lootarr is ready. The listener opens before the database is backed up and
// migrated: until then it answers only the health endpoints, saying what
// startup is doing (alive, not ready).
func (c cli) serve(ctx context.Context, ready func(addr string)) int {
	cfg, ok := c.load()
	if !ok {
		return 2 // invalid bootstrap config refuses start
	}
	applyRuntimeDefaults(c.in.Environ)
	if err := c.preflight(cfg, newLogger(c, cfg.Log.Level)); err != nil {
		fmt.Fprintln(c.stderr, "lootarr:", err)
		return 1
	}
	book := newBook(c, cfg)
	defer book.Close()
	log := book.Logger()
	gate := api.NewGate(cfg.Server.BasePath, version)
	srv, ln, err := listen(cfg, gate)
	if err != nil {
		log.Error("cannot start HTTP server", "err", err)
		return 1
	}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	log.Info("lootarr listening", "addr", ln.Addr().String(), "version", version,
		"configSource", cfg.Source.Kind, "configFile", cfg.Source.Path, "dataDir", cfg.Data.Dir)
	c.prepareModules(log)
	defer c.closeModules()
	k, err := startKernel(ctx, cfg, log, c.moduleStore(), gate.Phase)
	if err != nil {
		_ = srv.Close()
		fmt.Fprintln(c.stderr, "lootarr:", err)
		return 1
	}
	defer k.close()
	k.attachBook(book)
	c.recordProvisioned(k.bus)
	c.runModules(ctx, k.bus)
	if err := k.open(ctx, cfg, gate); err != nil {
		_ = srv.Close()
		k.log.Error("cannot start HTTP server", "err", err)
		return 1
	}
	config.WatchFile(ctx, cfg, c.in, plugin.Default, config.WatchInterval, k.onConfigChange)
	if ready != nil {
		ready(ln.Addr().String())
	}
	return k.wait(ctx, srv, served)
}

// preflight refuses root without --allow-root, applies the configured umask
// and proves the data and temp dirs are writable before anything is opened.
func (c cli) preflight(cfg *config.Config, log *slog.Logger) error {
	warning, err := preflight.Run(preflight.Options{
		ID: preflight.Current(), DataDir: cfg.Data.Dir, TempDir: os.TempDir(), Umask: cfg.Data.Umask,
		AllowRoot: c.has("allow-root"), Container: preflight.InContainer(preflight.FileExists, os.Getenv),
	})
	if warning != "" {
		log.Warn(warning)
	}
	return err
}

// newBook is the server's logger: stderr, the rotating file under the data
// folder and the recent lines of System › Logs.
func newBook(c cli, cfg *config.Config) *logbook.Book {
	var lv slog.Level
	_ = lv.UnmarshalText([]byte(cfg.Log.Level)) // validated by config
	return logbook.New(logbook.Options{Stderr: c.stderr, Dir: filepath.Join(cfg.Data.Dir, "logs"), Level: lv,
		RecentLines: cfg.Log.RecentLines, FileSize: cfg.Log.FileSize, Files: cfg.Log.Files})
}

// attachBook reports the log file's health: failing once it stops.
func (k *kernel) attachBook(b *logbook.Book) {
	k.book = b
	if _, _, ok := b.File(); ok {
		k.health.OK(logFileRef)
	}
	b.OnFileProblem(func(err error) {
		k.log.Warn("log file stopped; lines still go to the console and System › Logs", "err", err)
		k.health.Fail(logFileRef, health.ClassPath, err.Error())
	})
}

func newLogger(c cli, level string) *slog.Logger {
	var lv slog.Level
	_ = lv.UnmarshalText([]byte(level)) // validated by config
	return slog.New(slog.NewJSONHandler(c.stderr, &slog.HandlerOptions{Level: lv}))
}

// applyRuntimeDefaults sets GOMEMLIMIT=96MiB and GOGC=50 unless the
// environment chose (the runtime already honours the env vars).
func applyRuntimeDefaults(environ []string) {
	if !hasEnv(environ, "GOMEMLIMIT") {
		debug.SetMemoryLimit(96 << 20)
	}
	if !hasEnv(environ, "GOGC") {
		debug.SetGCPercent(50)
	}
}

func hasEnv(environ []string, name string) bool {
	for _, kv := range environ {
		if len(kv) > len(name) && kv[:len(name)+1] == name+"=" {
			return true
		}
	}
	return false
}

// startKernel opens the store (backing it up and migrating it when needed,
// reporting each phase) and starts the media pipeline.
func startKernel(ctx context.Context, cfg *config.Config, log *slog.Logger, mods app.Modules, phase func(string)) (*kernel, error) {
	if phase == nil {
		phase = func(string) {}
	}
	restorer := backup.Restorer{Log: log, Version: version, FreeSpace: rootfolders.FreeSpace}
	st, err := store.OpenWith(ctx, cfg.Data.Dir, store.Progress{Log: log, Phase: phase, Prepare: restorer.Prepare})
	if err != nil {
		return nil, err
	}
	k := &kernel{log: log, store: st}
	k.cfg.Store(cfg)
	for _, w := range cfg.Warnings {
		log.Warn(w)
	}
	k.bus = events.New(events.WithHistory(st.History(), func(err error) { log.Error("history write failed", "err", err) }))
	k.health = health.New(k.bus, st.Health(), nil)
	if list, err := st.Health().List(ctx); err == nil {
		k.health.Load(list)
	}
	k.startBackups(cfg)
	k.http = newOutbound(ctx, cfg, st, k.health, log)
	k.health.OK(configRef)
	k.jobs = scheduler.New(scheduler.Options{Store: st.Jobs(), Events: k.bus,
		OnError: func(job string, err error) { log.Warn("job failed", "job", job, "err", err) }})
	if err := k.registerJobs(ctx); err != nil {
		k.close()
		return nil, err
	}
	k.hub = events.NewHub(k.bus, 15*time.Second)
	phase("starting services")
	if k.app, err = app.New(ctx, app.Deps{Config: k.cfg.Load, Store: st, Bus: k.bus, Health: k.health, Jobs: k.jobs,
		HTTP: k.http, Plugins: plugin.Default, UIClients: k.hub.Clients, Log: log, Modules: mods, Version: version}); err != nil {
		k.close()
		return nil, err
	}
	k.jobs.Start(ctx)
	if err := k.app.Start(ctx); err != nil {
		k.close()
		return nil, err
	}
	log.Info("config applied", "reason", "start", "source", cfg.Source.Kind, "path", cfg.Source.Path)
	k.recordApply(domain.EvConfigApplied, domain.ConfigApply{Reason: "start"})
	return k, nil
}

// startBackups records the outcome of a restore applied at this start in
// history and sets up the backup service.
func (k *kernel) startBackups(cfg *config.Config) {
	if err := backup.Report(cfg.Data.Dir, k.bus); err != nil {
		k.log.Warn("restore outcome not recorded in history", "err", err)
	}
	k.backup = backup.New(backup.Options{DataDir: cfg.Data.Dir, Snapshot: k.store.Snapshot, Bus: k.bus, Health: k.health, Log: k.log,
		Version: version, FreeSpace: rootfolders.FreeSpace, Keep: cfg.Data.Backups.Keep, Interval: cfg.Data.Backups.Interval,
		Source: string(cfg.Source.Kind), NextRun: k.nextRun(backup.JobName)})
}

// newOutbound builds the shared outbound client and loads the rate limits
// it learned before the last restart.
func newOutbound(ctx context.Context, cfg *config.Config, st *store.Store, rep httpx.Reporter, log *slog.Logger) *httpx.Client {
	rl := cfg.Server.RateLearning
	c := httpx.New(httpx.Options{Version: version, Reporter: rep, Allow: cfg.Server.EgressAllow,
		Learning: httpx.Learning{Enabled: rl.Enabled, Headroom: rl.Headroom, ProbeEvery: rl.ProbeEvery, Store: st.RateLimits()},
		// Checks every dialled address again, so a name that resolves to a private address cannot
		// reach it unless a plugin setting names that host.
		Transport: wasm.GuardedTransport()})
	if err := c.RestoreLimits(ctx); err != nil {
		log.Warn("learned rate limits not loaded; they are learned again", "err", err)
	}
	return c
}

// registerJobs adds the kernel's own idempotent housekeeping jobs.
func (k *kernel) registerJobs(ctx context.Context) error {
	jobs := []scheduler.Job{
		{Name: "sessions.prune", Interval: time.Hour, Run: func(ctx context.Context) error {
			return k.store.Auth().PruneSessions(ctx, time.Now())
		}},
		{Name: "history.prune", Interval: 24 * time.Hour, Run: func(ctx context.Context) error {
			return k.store.History().Prune(ctx, time.Now().Add(-HistoryRetention))
		}},
	}
	for _, j := range jobs {
		if err := k.jobs.Register(ctx, j); err != nil {
			return err
		}
	}
	return k.registerBackups(ctx, k.cfg.Load().Data.Backups.Interval)
}

// registerBackups adds the scheduled backup unless it is off; the configured
// interval wins over one kept from an earlier start. The first due time is
// stored at once, so restarts before the first run do not keep moving it.
func (k *kernel) registerBackups(ctx context.Context, every time.Duration) error {
	if every == 0 { // off; the config allows 0 or at least an hour
		return nil
	}
	if err := k.jobs.Register(ctx, scheduler.Job{Name: backup.JobName, Interval: every, Run: k.backup.Scheduled}); err != nil {
		return err
	}
	// Register always sets a due time; a kept interval that differs is replaced and the due time with it.
	if st, _ := k.job(backup.JobName); st.Interval != every {
		return k.jobs.SetInterval(backup.JobName, every)
	}
	return nil
}

func (k *kernel) job(name string) (domain.JobState, bool) {
	for _, j := range k.jobs.List() {
		if j.Name == name {
			return j, true
		}
	}
	return domain.JobState{}, false
}

// nextRun is when a job runs next, read when asked.
func (k *kernel) nextRun(name string) func() *time.Time {
	return func() *time.Time {
		st, _ := k.job(name)
		return st.NextRun
	}
}

// listen opens the listener with h serving it.
func listen(cfg *config.Config, h http.Handler) (*http.Server, net.Listener, error) {
	ln, err := net.Listen("tcp", cfg.Server.Address)
	if err != nil {
		return nil, nil, err
	}
	return &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 120 * time.Second}, ln, nil
}

// open builds the API and hands it every request the gate receives.
func (k *kernel) open(ctx context.Context, cfg *config.Config, gate *api.Gate) error {
	if err := api.EnsureAPIKey(ctx, k.store.Auth()); err != nil {
		return err
	}
	a, err := api.New(ctx, api.Deps{
		Version: version, Started: time.Now(), BasePath: cfg.Server.BasePath, AuthMode: cfg.Auth.Mode,
		Auth: k.store.Auth(), History: k.store.History(), Jobs: k.jobs, Health: k.health, Plugins: plugin.Default,
		Config: k.cfg.Load, Export: k.app.ExportConfig, Events: k.hub, UI: web.Assets(),
		DBSize: k.store.Size, Ready: k.ready, Log: k.log, Mounts: append(k.app.Mounts(), k.kernelMounts()...),
	})
	if err != nil {
		return err
	}
	gate.Open(a.Handler())
	k.log.Info("lootarr ready")
	return nil
}

// kernelMounts are the kernel's own routes beside the modules'.
func (k *kernel) kernelMounts() []func(api.Mounter) {
	mounts := []func(api.Mounter){k.mountRateLimits, k.backup.Mount}
	if k.book != nil {
		mounts = append(mounts, k.book.Mount)
	}
	return mounts
}

// mountRateLimits serves what the outbound client learned about each
// service's rate limit, read-only.
func (k *kernel) mountRateLimits(m api.Mounter) {
	m.Handle("GET /api/v1/system/ratelimits", func(w http.ResponseWriter, _ *http.Request) {
		api.WriteJSON(w, http.StatusOK, map[string]any{"enabled": k.http.LearningEnabled(), "items": k.http.RateLimits()})
	})
}

// ready is the readiness probe: the database answers.
func (k *kernel) ready(ctx context.Context) error {
	return k.store.R().QueryRowContext(ctx, "SELECT 1").Scan(new(int))
}

// wait serves until ctx ends, then shuts down within ShutdownGrace.
func (k *kernel) wait(ctx context.Context, srv *http.Server, served <-chan error) int {
	select {
	case err := <-served:
		k.log.Error("HTTP server stopped", "err", err)
		return 1
	case <-ctx.Done():
	}
	k.log.Info("shutting down")
	sctx, cancel := context.WithTimeout(context.Background(), ShutdownGrace)
	defer cancel()
	err := errors.Join(srv.Shutdown(sctx), k.jobs.Stop(sctx))
	if err != nil {
		k.log.Warn("unclean shutdown", "err", err)
	}
	return 0
}

func (k *kernel) close() {
	if k.app != nil {
		k.app.Close()
	}
	if k.jobs != nil {
		ctx, cancel := context.WithTimeout(context.Background(), ShutdownGrace/2) // a job on a dead mount never ends
		defer cancel()
		_ = k.jobs.Stop(ctx)
	}
	if k.bus != nil {
		k.bus.Close()
	}
	if err := k.store.Close(); err != nil && !errors.Is(err, sql.ErrConnDone) {
		k.log.Warn("database close", "err", err)
	}
}

// onConfigChange handles a watched file: live sections are swapped in for
// the API (the config apply pipeline consumes them), bootstrap changes ask for
// a restart, invalid files keep the last good config and fail the health.
func (k *kernel) onConfigChange(ch config.Change) {
	switch {
	case ch.Missing:
		k.health.Fail(configRef, health.ClassConfig, "config file missing; keeping the current configuration")
		k.log.Warn("config file missing; keeping the current configuration")
		k.recordApply(domain.EvConfigApplyFailed, domain.ConfigApply{Reason: "missing", Error: "config file missing"})
	case ch.Err != nil:
		k.health.Fail(configRef, health.ClassConfig, ch.Err.Error())
		k.log.Warn("config file invalid; keeping the current configuration", "err", ch.Err)
		k.recordApply(domain.EvConfigApplyFailed, domain.ConfigApply{Reason: "invalid", Error: ch.Err.Error()})
	default:
		k.cfg.Store(ch.Config)
		k.app.OnConfig(ch.Config)
		k.health.OK(configRef)
		k.log.Info("config file changed", "live", ch.Live, "bootstrap", ch.Bootstrap)
		if len(ch.Bootstrap) > 0 {
			k.log.Warn("bootstrap keys changed; restart lootarr to apply them", "sections", ch.Bootstrap)
		}
		k.recordApply(domain.EvConfigApplied, domain.ConfigApply{Reason: "file-changed", Live: ch.Live, Bootstrap: ch.Bootstrap})
	}
}

// recordApply records a config apply outcome in History, with the source
// of the config in use.
func (k *kernel) recordApply(typ domain.EventType, data domain.ConfigApply) {
	src := k.cfg.Load().Source
	data.Source, data.Path = string(src.Kind), src.Path
	if _, err := k.bus.Publish(domain.Event{Type: typ, Actor: "system", Data: data}); err != nil {
		k.log.Warn("record config apply", "err", err)
	}
}
