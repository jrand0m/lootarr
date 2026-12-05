package tvauto

import (
	"context"
	"errors"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/parse"
	"github.com/jrand0m/lootarr/internal/queue"
	"github.com/jrand0m/lootarr/internal/tv"
)

// Summary is the result of one or more searches.
type Summary struct {
	Searches int `json:"searches"`
	// InQueue counts the episodes left out because a live download
	// already covers them.
	InQueue int `json:"inQueue,omitempty"`
	automation.Summary
}

func (s *Summary) add(o automation.Summary) {
	s.Searches++
	s.Indexers += o.Indexers
	s.Failed += o.Failed
	s.Releases += o.Releases
	s.Accepted += o.Accepted
	s.Grabbed = first(s.Grabbed, o.Grabbed)
	s.Shadowed = first(s.Shadowed, o.Shadowed)
}

func (s *Summary) merge(o Summary) {
	n := s.Searches + o.Searches
	s.add(o.Summary)
	s.Searches = n
	s.InQueue += o.InQueue
}

func first(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// scope is one series with the episodes a search may cover.
type scope struct {
	series   domain.Series
	episodes []domain.Episode
	files    map[int64]*decide.CurrentFile
}

func (s *Service) scopeOf(ctx context.Context, seriesID int64) (scope, error) {
	ser, err := s.d.TV.Series(ctx, seriesID)
	if err != nil {
		return scope{}, err
	}
	eps, err := s.d.TV.Episodes(ctx, seriesID)
	return scope{series: ser, episodes: eps, files: map[int64]*decide.CurrentFile{}}, err
}

func (sc scope) byID(id int64) (domain.Episode, bool) {
	for _, e := range sc.episodes {
		if e.ID == id {
			return e, true
		}
	}
	return domain.Episode{}, false
}

// targets gathers what the decision needs about each covered episode.
func (s *Service) targets(ctx context.Context, sc scope, covered []domain.Episode, rel domain.Release) []tv.Target {
	out := make([]tv.Target, len(covered))
	for i, e := range covered {
		cur, ok := sc.files[e.ID]
		if !ok {
			cur = s.current(ctx, e)
			sc.files[e.ID] = cur
		}
		out[i] = tv.Target{Episode: e, Current: cur, Context: s.context(ctx, e, rel)}
	}
	return out
}

// context holds the lookups of one episode's decision. An episode a live
// download covers is in the queue whatever that download's quality: one
// source per episode; an upgrade waits for the import.
func (s *Service) context(ctx context.Context, e domain.Episode, rel domain.Release) decide.Context {
	c := decide.Context{Now: s.d.Now(), Payload: s.d.Payload}
	var err1, err2 error
	c.Blocklisted, err1 = s.d.Blocklist.Has(ctx, e.Ref(), domain.IdentityOf(rel))
	c.GrabbedBefore, err2 = s.d.Queue.GrabbedBefore(ctx, e.Ref(), rel)
	c.InQueue = s.inQueue(ctx, e.ID)
	s.warn("decision lookups", errors.Join(err1, err2), "episode", e.ID)
	return c
}

// inQueue reports whether a live download covers the episode: a single, a
// season or a multi-season pack (a download a hinted grab replaces does not
// count). A failed lookup counts as not queued.
func (s *Service) inQueue(ctx context.Context, id int64) bool {
	queued, err := automation.QueuedQualities(ctx, s.d.Queue, domain.ItemRef{Kind: domain.KindTV, ID: id})
	s.warn("queue lookup", err, "episode", id)
	return err == nil && len(queued) > 0
}

// Unqueued keeps, in order, the episode ids no live download covers: the
// backlog searches only those.
func (s *Service) Unqueued(ctx context.Context, ids []int64) []int64 {
	var out []int64
	for _, id := range ids {
		if !s.inQueue(ctx, id) {
			out = append(out, id)
		}
	}
	return out
}

// unqueued splits episodes into those no live download covers and the
// number left out because one does.
func (s *Service) unqueued(ctx context.Context, eps []domain.Episode) ([]domain.Episode, int) {
	var out []domain.Episode
	for _, e := range eps {
		if !s.inQueue(ctx, e.ID) {
			out = append(out, e)
		}
	}
	return out, len(eps) - len(out)
}

// decideOne decides a release for the episodes of the scope it covers.
func (s *Service) decideOne(ctx context.Context, sc scope, rel domain.Release) automation.Decided {
	covered := tv.Covered(parse.ParseRelease(rel.Title).Episode, sc.episodes)
	profile := tv.ProfileOrDefault(sc.series.ProfileKey)
	return automation.NewDecided(rel, tv.Decide(sc.series, profile, rel, s.targets(ctx, sc, covered, rel), nil))
}

// collect queries every indexer within the search budget, dedupes, decides
// each release and streams it.
func (s *Service) collect(ctx context.Context, sc scope, req domain.SearchRequest, em automation.Emitter) ([]automation.Decided, automation.Summary) {
	var out []automation.Decided
	seen := map[string]bool{}
	g := automation.Gatherer{Log: s.d.Log}
	sum := g.Gather(ctx, s.d.Indexers(), req, em, func(_ automation.Indexer, rels []domain.Release) {
		for _, rel := range rels {
			if key := automation.IdentityKey(rel); !seen[key] {
				seen[key] = true
				_ = s.recent.Put(ctx, rel)
				d := s.decideOne(ctx, sc, rel)
				_ = em.Record(d)
				out = append(out, d)
			}
		}
	})
	sum.Releases = len(out)
	return out, sum
}

// run performs one automatic search and grabs the best accepted release.
func (s *Service) run(ctx context.Context, sc scope, req domain.SearchRequest, origin domain.SearchOrigin) automation.Summary {
	ds, sum := s.collect(ctx, sc, req, automation.NopEmitter)
	if top, n, ok := automation.Best(ds); ok {
		sum.Accepted = n
		switch _, err := s.grab(ctx, sc, top, origin, false, ""); {
		case err == nil:
			sum.Grabbed = top.Release.Title
		case errors.Is(err, automation.ErrShadowed):
			sum.Shadowed = top.Release.Title
		default:
			s.warn("grab", err, "release", top.Release.Title)
		}
	}
	res := domain.SearchEventData{Origin: origin, Indexers: sum.Indexers, Failed: sum.Failed, Releases: sum.Releases,
		Accepted: sum.Accepted, Grabbed: sum.Grabbed, Rejections: automation.Rejections(ds)}
	s.record(ctx, req.ItemRefs, res)
	s.publish(domain.EvSearchCompleted, "automation", s.items(sc, req.ItemRefs), res)
	return sum
}

// record keeps the search's result on every episode it searched.
func (s *Service) record(ctx context.Context, refs []domain.ItemRef, res domain.SearchEventData) {
	if s.d.Searches == nil {
		return
	}
	at := s.d.Now().UTC()
	for _, ref := range refs {
		s.warn("save search state", automation.RecordSearch(ctx, s.d.Searches, ref, at, res), "episode", ref.ID)
	}
}

// items names episode refs of the scope for events.
func (s *Service) items(sc scope, refs []domain.ItemRef) []domain.EventItem {
	out := make([]domain.EventItem, 0, len(refs))
	for _, r := range refs {
		e, ok := sc.byID(r.ID)
		if !ok {
			e = domain.Episode{ID: r.ID}
		}
		out = append(out, e.EventItem(sc.series.Title))
	}
	return out
}

// grab sends a decided release to the queue linked to every covered
// episode; in shadow mode it records decision.shadowed instead.
func (s *Service) grab(ctx context.Context, sc scope, d automation.Decided, origin domain.SearchOrigin, override bool, to domain.ObjectKey) (domain.Grab, error) {
	return s.grabWith(ctx, sc, d, origin, override, automation.HintGrab{Downloader: to})
}

// grabWith is grab with what a hinted grab adds. A grab of several episodes
// supersedes the downloads of those episodes that have not started.
func (s *Service) grabWith(ctx context.Context, sc scope, d automation.Decided, origin domain.SearchOrigin, override bool, h automation.HintGrab) (domain.Grab, error) {
	to := h.Downloader
	items := s.items(sc, d.Decision.ItemRefs)
	switch mode := s.d.Modes.Of(domain.KindTV); mode {
	case domain.ModeShadow:
		s.publish(domain.EvDecisionShadowed, automation.ActorOf(origin), items, domain.GrabEventData{Release: d.Release,
			Decision: d.Decision, Origin: origin, Override: override, Downloader: to})
		return domain.Grab{}, automation.ErrShadowed
	case domain.ModeDisabled:
		return domain.Grab{}, domain.ModeError{Kind: domain.KindTV, Mode: mode}
	}
	if len(items) == 0 {
		return domain.Grab{}, errors.New("release covers no episode of " + sc.series.Title)
	}
	g, err := s.d.Queue.Grab(ctx, queue.GrabRequest{Kind: domain.KindTV, Items: items, Release: d.Release,
		Decision: d.Decision, Origin: origin, Override: override, Downloader: to, Payload: h.Payload, Replaces: h.Replaces,
		Supersede: len(items) > 1}) // a pack takes over the singles it covers that have not started
	if err == nil {
		for _, it := range items {
			s.refreshEpisode(ctx, it.Ref.ID)
		}
	}
	return g, err
}

// SearchEpisode searches one episode and grabs the best release; an episode
// in the queue is not searched.
func (s *Service) SearchEpisode(ctx context.Context, id int64, origin domain.SearchOrigin) (Summary, error) {
	if err := s.searchable(); err != nil {
		return Summary{}, err
	}
	if s.inQueue(ctx, id) {
		return Summary{InQueue: 1}, nil
	}
	e, err := s.d.TV.Episode(ctx, id)
	if err != nil {
		return Summary{}, err
	}
	sc, err := s.scopeOf(ctx, e.SeriesID)
	if err != nil {
		return Summary{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var sum Summary
	sum.add(s.run(ctx, sc, tv.EpisodeRequest(sc.series, e, origin), origin))
	return sum, nil
}

// SearchSeason searches a season pack first and falls back to the wanted
// episodes one by one when no pack is grabbed.
func (s *Service) SearchSeason(ctx context.Context, seriesID int64, season int, origin domain.SearchOrigin) (Summary, error) {
	if err := s.searchable(); err != nil {
		return Summary{}, err
	}
	sc, err := s.scopeOf(ctx, seriesID)
	if err != nil {
		return Summary{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.season(ctx, sc, season, origin), nil
}

// season searches the pack, then the wanted episodes one by one. Episodes
// in the queue are left out; with some in the queue the pack is only
// searched while two or more episodes are still needed.
func (s *Service) season(ctx context.Context, sc scope, season int, origin domain.SearchOrigin) Summary {
	free, queued := s.unqueued(ctx, s.wantedIn(sc, season))
	sum := Summary{InQueue: queued}
	if queued == 0 || len(free) > 1 {
		sum.add(s.run(ctx, sc, tv.SeasonRequest(sc.series, season, inSeason(sc.episodes, season), origin), origin))
		if sum.Grabbed != "" || sum.Shadowed != "" {
			return sum
		}
	}
	sum.merge(s.episodes(ctx, sc, free, origin))
	return sum
}

func (s *Service) episodes(ctx context.Context, sc scope, eps []domain.Episode, origin domain.SearchOrigin) Summary {
	var sum Summary
	for _, e := range eps {
		if _, still := s.index.Wanted(e.ID); still {
			sum.add(s.run(ctx, sc, tv.EpisodeRequest(sc.series, e, origin), origin))
		}
	}
	return sum
}

func inSeason(eps []domain.Episode, season int) []domain.Episode {
	var out []domain.Episode
	for _, e := range eps {
		if e.Season == season {
			out = append(out, e)
		}
	}
	return out
}

func (s *Service) wantedIn(sc scope, season int) []domain.Episode {
	return s.wanted(inSeason(sc.episodes, season))
}

// wanted keeps the episodes in the wanted index.
func (s *Service) wanted(eps []domain.Episode) []domain.Episode {
	var out []domain.Episode
	for _, e := range eps {
		if _, ok := s.index.Wanted(e.ID); ok {
			out = append(out, e)
		}
	}
	return out
}

// SearchSeries searches every wanted episode of a series that is not in
// the queue: a season pack first for fully aired seasons with enough
// episodes missing, single episodes otherwise.
func (s *Service) SearchSeries(ctx context.Context, seriesID int64, origin domain.SearchOrigin) (Summary, error) {
	if err := s.searchable(); err != nil {
		return Summary{}, err
	}
	sc, err := s.scopeOf(ctx, seriesID)
	if err != nil {
		return Summary{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var sum Summary
	wanted, queued := s.wantedSet(ctx, sc)
	for _, p := range Plan(sc.series, sc.episodes, wanted, s.d.Now(), s.d.PackThreshold) {
		if p.Pack {
			sum.merge(s.season(ctx, sc, p.Season, origin))
			continue
		}
		sum.merge(s.episodes(ctx, sc, p.Episodes, origin))
	}
	sum.InQueue = queued
	return sum, nil
}

// wantedSet is the series' wanted episodes no live download covers, and how
// many wanted episodes one does.
func (s *Service) wantedSet(ctx context.Context, sc scope) (map[int64]bool, int) {
	free, queued := s.unqueued(ctx, s.wanted(sc.episodes))
	out := map[int64]bool{}
	for _, e := range free {
		out[e.ID] = true
	}
	return out, queued
}
