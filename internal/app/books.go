// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"context"
	"errors"
	"sync"

	"github.com/jrand0m/lootarr/internal/api"
	"github.com/jrand0m/lootarr/internal/bookauto"
	"github.com/jrand0m/lootarr/internal/books"
	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/mcp"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/plugins/openlibrary"
	"github.com/jrand0m/lootarr/internal/scheduler"
)

// The book media kind's wiring. Books are built only while their mode is
// active or shadow: disabled books have no service, no running jobs and no
// subscription, and their routes answer 409.

// bookRuntime is the running books module, nil while books are off.
type bookRuntime struct {
	mu       sync.Mutex
	svc      *books.Service
	auto     *bookauto.Service
	cancel   context.CancelFunc // ends the event subscription
	events   sync.WaitGroup     // the event listener, waited for before the bundles
	mode     domain.KindMode
	jobsDone bool
}

// running answers the running service and automation (nil while books are off).
func (b *bookRuntime) running() (*books.Service, *bookauto.Service) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.svc, b.auto
}

// current answers the running service (nil while books are off).
func (b *bookRuntime) current() *books.Service { s, _ := b.running(); return s }

// automation answers the running book automation (nil while books are off).
func (b *bookRuntime) automation() *bookauto.Service { _, s := b.running(); return s }

// booksOn reports whether a mode runs books: an unset mode is off, as the
// configuration's default is.
func booksOn(m domain.KindMode) bool { return m == domain.ModeActive || m == domain.ModeShadow }

// applyBooks starts or stops the books module for the current book mode.
func (a *App) applyBooks(ctx context.Context) {
	if ctx == nil || ctx.Err() != nil {
		return
	}
	b := &a.books
	b.mu.Lock()
	defer b.mu.Unlock()
	mode := a.mode(domain.KindBook)
	switch {
	case booksOn(mode) && b.svc == nil:
		a.startBooks(ctx, mode)
	case !booksOn(mode) && b.svc != nil:
		a.stopBooks(mode)
	}
	b.mode = mode
	if b.jobsDone {
		for _, j := range a.bookJobs() {
			a.warn("book job "+j.Name, a.d.Jobs.SetEnabled(j.Name, b.svc != nil))
		}
	}
}

// startBooks builds and starts the module and registers its jobs once (lock held).
func (a *App) startBooks(ctx context.Context, mode domain.KindMode) {
	b := &a.books
	st := a.d.Store
	b.svc = books.New(books.Deps{Repo: st.Books(), Files: st.Library(), Cache: st.Metadata(), Pub: a.d.Bus, Metadata: a.bookMetadata,
		RefreshDays: a.bookRefreshDays, RootFolders: a.bookRoots, Naming: a.namingOf(domain.KindBook), Modes: a.mode, Storage: a.away, Art: a.art, Import: a.Importer.ImportNow, Log: a.d.Log})
	b.svc.Start(ctx)
	b.auto = bookauto.New(bookauto.Deps{Books: st.Books(), Files: st.Library(), Queue: a.Queue, Blocklist: st.Blocklist(), Indexers: a.indexers,
		Pub: a.d.Bus, Payload: decide.PayloadPolicy{}, Modes: a.mode, Storage: a.away, Recent: st.RecentReleases(), Searches: st.Searches(), Nice: a.niceSettings, Log: a.d.Log})
	a.warn("books: wanted index", b.auto.Rebuild(ctx))
	var sub context.Context
	sub, b.cancel = context.WithCancel(ctx)
	events := a.d.Bus.Subscribe(256, typeIn(domain.EvItemAdded, domain.EvItemUpdated, domain.EvItemDeleted, domain.EvItemAvailable,
		domain.EvImportCompleted, domain.EvFileDeleted, domain.EvGrabSent, domain.EvDownloadFailed, domain.EvGrabFailed,
		domain.EvPayloadRejected, domain.EvDownloadRemoved))
	b.events.Add(1)
	go func(auto *bookauto.Service) {
		defer b.events.Done()
		defer events.Close()
		for ev, err := events.Next(sub); err == nil; ev, err = events.Next(sub) {
			auto.OnEvents(sub, ev)
		}
	}(b.auto)
	b.auto.StartBundles(sub)
	a.d.Log.Info("books: started", "from", b.mode, "to", mode)
	if !b.jobsDone {
		for _, j := range a.bookJobs() {
			a.warn("register "+j.Name, a.d.Jobs.Register(ctx, j))
		}
		b.jobsDone = true
	}
}

// stopBooks stops the module (lock held).
func (a *App) stopBooks(mode domain.KindMode) {
	a.d.Log.Info("books: stopped", "from", a.books.mode, "to", mode)
	a.books.halt()
}

// halt ends the subscription and waits for searches and fetches (lock held).
func (b *bookRuntime) halt() {
	b.cancel()
	b.events.Wait() // no event can add a bundle once the listener is gone
	b.auto.WaitBundles()
	b.svc.Stop()
	b.svc, b.auto = nil, nil
}

// closeBooks stops the module at shutdown.
func (a *App) closeBooks() {
	b := &a.books
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.svc != nil {
		b.halt()
	}
}

// bookJobs are the module's jobs; each runs on the service of the moment.
func (a *App) bookJobs() []scheduler.Job {
	run := func(fn func(*books.Service, context.Context) error) func(context.Context) error {
		return func(ctx context.Context) error {
			if s := a.books.current(); s != nil {
				return fn(s, ctx)
			}
			return nil
		}
	}
	return []scheduler.Job{
		{Name: books.RefreshJob, Interval: books.RefreshInterval, Heavy: true, Run: run((*books.Service).RefreshDue)},
		{Name: books.ReleaseJob, Interval: books.ReleaseInterval, Run: run((*books.Service).CheckReleased)},
	}
}

// bookMetadataInstance is the first usable book metadata instance.
func (a *App) bookMetadataInstance() (plugin.Settings, plugin.BookMetadata, bool) {
	list := usable[plugin.BookMetadata](a, plugin.KindMetadata)
	if len(list) == 0 {
		return nil, nil, false
	}
	return list[0].Settings, list[0].Impl, true
}

func (a *App) bookMetadata() (plugin.BookMetadata, bool) {
	_, md, ok := a.bookMetadataInstance()
	return md, ok
}

// bookRefreshDays is the refresh cadence the book metadata instance sets.
func (a *App) bookRefreshDays() int {
	s, _, _ := a.bookMetadataInstance()
	return openlibrary.RefreshDays(s)
}

func (a *App) bookRoots() []string { return a.rootsOf(domain.KindBook) }

// rootsOf are the root folder paths of one media kind.
func (a *App) rootsOf(k domain.MediaKind) []string {
	var out []string
	for _, r := range a.roots() {
		if r.Kind == k {
			out = append(out, r.Path)
		}
	}
	return out
}

// bookItem names a book item reference for queue events.
func (a *App) bookItem(ctx context.Context, r domain.ItemRef) domain.EventItem {
	if s := a.books.current(); s != nil {
		return s.Item(ctx, r)
	}
	return domain.EventItem{Ref: r}
}

// mountBooks registers the book routes once; they answer 409 while books are off.
func (a *App) mountBooks(m api.Mounter) {
	books.Mount(m, a.books.current)
	bookauto.Mount(m, a.books.automation)
}

// mcpBooks is the running book library for the assistant (nil while off).
func (a *App) mcpBooks() mcp.Books { return orNil[mcp.Books](a.books.current()) }

// orNil is p as the interface I, or a nil I when p is nil: never an
// interface holding a typed nil.
func orNil[I any, T any](p *T) I {
	var out I
	if p != nil {
		out = any(p).(I)
	}
	return out
}

// bookWanted lists the wanted book units for the backlog (none while off).
func (a *App) bookWanted() []int64 {
	if s := a.books.automation(); s != nil {
		return s.Index().IDs()
	}
	return nil
}

// searchBooks searches wanted book units for the backlog.
func (a *App) searchBooks(ctx context.Context, ids []int64) {
	if s := a.books.automation(); s != nil {
		s.SearchWanted(ctx, ids)
	}
}

// bookPort files book imports into the running books module; while books
// are off every import is refused as disabled.
type bookPort struct{ a *App }

func (p bookPort) svc() (*books.Service, error) {
	if s := p.a.books.current(); s != nil {
		return s, nil
	}
	return nil, errBooksOff
}

var errBooksOff = errors.New("books are disabled")

func (p bookPort) ImportTarget(ctx context.Context, unitID int64, name string) (books.ImportTarget, error) {
	s, err := p.svc()
	if err != nil {
		return books.ImportTarget{}, err
	}
	return s.ImportTarget(ctx, unitID, name)
}

func (p bookPort) Assignment(ctx context.Context, downloadID int64) (books.Assignment, bool, error) {
	s, err := p.svc()
	if err != nil {
		return books.Assignment{}, false, err
	}
	return s.Assignment(ctx, downloadID)
}

func (p bookPort) Block(ctx context.Context, downloadID, unitID int64, m books.Match) error {
	s, err := p.svc()
	if err != nil {
		return err
	}
	return s.Block(ctx, downloadID, unitID, m)
}

func (p bookPort) FileUnit(ctx context.Context, downloadID, unitID int64, files []domain.BookFile) error {
	s, err := p.svc()
	if err != nil {
		return err
	}
	return s.FileUnit(ctx, downloadID, unitID, files)
}

func (p bookPort) FilePath(t books.ImportTarget, part, parts int, ext, original string) string {
	return books.FilePath(t.Author, t.Work, t.Unit, part, parts, ext, original, p.a.namingOf(domain.KindBook)())
}
