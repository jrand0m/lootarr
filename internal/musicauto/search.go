// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package musicauto

import (
	"context"
	"errors"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/music"
	"github.com/jrand0m/lootarr/internal/parse"
	"github.com/jrand0m/lootarr/internal/queue"
)

// Summary is the result of one or more album searches.
type Summary struct {
	automation.Searched
}

// scope is one album with its artist and what is on disk for it.
type scope struct {
	artist domain.Artist
	album  domain.Album
	cur    *decide.CurrentFile
}

func (s *Service) scopeOf(ctx context.Context, albumID int64) (scope, error) {
	al, err := s.d.Music.Album(ctx, albumID)
	if err != nil {
		return scope{}, err
	}
	ar, err := s.d.Music.Artist(ctx, al.ArtistID)
	if err != nil {
		return scope{}, err
	}
	e := s.entry(ctx, ar, al)
	return scope{artist: ar, album: al, cur: e.Cur}, nil
}

func (s *Service) context(ctx context.Context, sc scope, p decide.QualityProfile, rel domain.Release) decide.Context {
	c := decide.Context{Now: s.d.Now(), Payload: s.d.Payload}
	ref := sc.album.Ref()
	var err1, err2, err3 error
	c.Blocklisted, err1 = s.d.Blocklist.Has(ctx, ref, domain.IdentityOf(rel))
	c.GrabbedBefore, err2 = s.d.Queue.GrabbedBefore(ctx, ref, rel)
	c.QueuedEqualOrBetter, err3 = s.queuedEqualOrBetter(ctx, ref, p, rel)
	s.warn("decision lookups", errors.Join(err1, err2, err3), "album", sc.album.ID)
	return c
}

func (s *Service) queuedEqualOrBetter(ctx context.Context, ref domain.ItemRef, p decide.QualityProfile, rel domain.Release) (bool, error) {
	queued, err := automation.QueuedQualities(ctx, s.d.Queue, ref)
	if err != nil || len(queued) == 0 {
		return false, err
	}
	cand, _ := decide.AudioQualityOf(parse.ParseMusic(rel.Title))
	candRank, _ := p.Rank(cand.ID)
	return automation.QueuedAtLeast(p, queued, candRank), nil
}

// decideOne decides a release for the album of the scope.
func (s *Service) decideOne(ctx context.Context, sc scope, rel domain.Release) automation.Decided {
	p := music.ProfileOrDefault(sc.artist.ProfileKey)
	t := music.Target{Artist: sc.artist, Album: sc.album, Current: sc.cur, Context: s.context(ctx, sc, p, rel),
		Released: music.IsReleased(sc.album, s.d.Now())}
	return automation.NewDecided(rel, music.Decide(t, p, rel))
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

// run performs one automatic album search and grabs the best accepted release.
func (s *Service) run(ctx context.Context, sc scope, origin domain.SearchOrigin) automation.Summary {
	req := music.AlbumRequest(sc.artist, sc.album, origin)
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
	if s.d.Searches != nil {
		err := automation.RecordSearch(ctx, s.d.Searches, sc.album.Ref(), s.d.Now().UTC(), res)
		s.warn("save search state", err, "album", sc.album.ID)
	}
	s.publish(domain.EvSearchCompleted, "automation", []domain.EventItem{sc.album.EventItem(sc.artist.Name)}, res)
	return sum
}

// grab sends a decided release to the queue linked to the album; in shadow
// mode it records decision.shadowed instead.
func (s *Service) grab(ctx context.Context, sc scope, d automation.Decided, origin domain.SearchOrigin, override bool, to domain.ObjectKey) (domain.Grab, error) {
	return s.grabWith(ctx, sc, d, origin, override, automation.HintGrab{Downloader: to})
}

// grabWith is grab with what a hinted grab adds.
func (s *Service) grabWith(ctx context.Context, sc scope, d automation.Decided, origin domain.SearchOrigin, override bool, h automation.HintGrab) (domain.Grab, error) {
	to := h.Downloader
	items := []domain.EventItem{sc.album.EventItem(sc.artist.Name)}
	switch mode := s.d.Modes.Of(domain.KindMusic); mode {
	case domain.ModeShadow:
		s.publish(domain.EvDecisionShadowed, automation.ActorOf(origin), items, domain.GrabEventData{Release: d.Release,
			Decision: d.Decision, Origin: origin, Override: override, Downloader: to})
		return domain.Grab{}, automation.ErrShadowed
	case domain.ModeDisabled:
		return domain.Grab{}, domain.ModeError{Kind: domain.KindMusic, Mode: mode}
	}
	g, err := s.d.Queue.Grab(ctx, queue.GrabRequest{Kind: domain.KindMusic, Items: items, Release: d.Release,
		Decision: d.Decision, Origin: origin, Override: override, Downloader: to, Payload: h.Payload, Replaces: h.Replaces, Held: h.Held})
	if err == nil {
		s.refreshAlbum(ctx, sc.album.ID)
	}
	return g, err
}

// SearchAlbum searches one album and grabs the best release.
func (s *Service) SearchAlbum(ctx context.Context, id int64, origin domain.SearchOrigin) (Summary, error) {
	if err := s.searchable(); err != nil {
		return Summary{}, err
	}
	sc, err := s.scopeOf(ctx, id)
	if err != nil {
		return Summary{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var sum Summary
	sum.Add(s.run(ctx, sc, origin))
	return sum, nil
}

// SearchArtist searches every wanted album of an artist, one by one.
func (s *Service) SearchArtist(ctx context.Context, artistID int64, origin domain.SearchOrigin) (Summary, error) {
	if err := s.searchable(); err != nil {
		return Summary{}, err
	}
	if _, err := s.d.Music.Artist(ctx, artistID); err != nil {
		return Summary{}, err
	}
	var sum Summary
	for _, id := range s.index.OfArtist(artistID) {
		one, err := s.SearchAlbum(ctx, id, origin)
		s.warn("album search", err, "album", id)
		sum.Add(one.Summary)
	}
	return sum, nil
}

// Interactive streams every decision for one album.
func (s *Service) Interactive(ctx context.Context, albumID int64, em automation.Emitter) (automation.Summary, error) {
	if err := s.searchable(); err != nil {
		return automation.Summary{}, err
	}
	sc, err := s.scopeOf(ctx, albumID)
	if err != nil {
		return automation.Summary{}, err
	}
	ds, sum := s.collect(ctx, sc, music.AlbumRequest(sc.artist, sc.album, domain.OriginInteractive), em)
	return automation.Explain(sum, ds, s.d.Modes.Of(domain.KindMusic)), nil
}

// GrabRelease grabs a release from a recent search by hand for an album:
// the release is decided again; accepted and "allowed" overrides go
// through, "confirm" needs confirm, "never" is refused.
func (s *Service) GrabRelease(ctx context.Context, albumID int64, releaseID string, confirm bool) (domain.Grab, automation.Decided, error) {
	return s.GrabReleaseTo(ctx, albumID, releaseID, confirm, "")
}

// GrabReleaseTo is GrabRelease sent to one download client; an empty key
// picks the first usable client for the release's protocol.
func (s *Service) GrabReleaseTo(ctx context.Context, albumID int64, releaseID string, confirm bool, to domain.ObjectKey) (domain.Grab, automation.Decided, error) {
	sc, d, err := s.decideRecent(ctx, albumID, releaseID)
	if err != nil {
		return domain.Grab{}, d, err
	}
	if err := automation.OverrideAllowed(d.Decision, confirm); err != nil {
		return domain.Grab{}, d, err
	}
	g, err := s.grab(ctx, sc, d, domain.OriginInteractive, !d.Decision.Accepted, to)
	return g, d, err
}

// DecideRelease decides a release from a recent search for an album exactly
// as a grab of it would, without sending anything.
func (s *Service) DecideRelease(ctx context.Context, albumID int64, releaseID string) (automation.Decided, error) {
	if err := s.searchable(); err != nil {
		return automation.Decided{}, err
	}
	_, d, err := s.decideRecent(ctx, albumID, releaseID)
	return d, err
}

// decideRecent looks up the album and the recent release and decides it.
func (s *Service) decideRecent(ctx context.Context, albumID int64, releaseID string) (scope, automation.Decided, error) {
	sc, err := s.scopeOf(ctx, albumID)
	if err != nil {
		return sc, automation.Decided{}, err
	}
	rel, ok := s.recent.Get(ctx, releaseID)
	if !ok {
		return sc, automation.Decided{}, automation.ErrUnknownRelease
	}
	return sc, s.decideOne(ctx, sc, rel), nil
}
