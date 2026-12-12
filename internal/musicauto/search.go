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
type Summary = automation.Searched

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

// context holds the lookups of the album's decision.
func (s *Service) context(ctx context.Context, sc scope, p decide.QualityProfile, rel domain.Release) decide.Context {
	cand, _ := decide.AudioQualityOf(parse.ParseMusic(rel.Title))
	return s.ops().Lookups(ctx, sc.album.Ref(), rel, p, cand.ID)
}

// decideOne decides a release for the album of the scope.
func (s *Service) decideOne(ctx context.Context, sc scope, rel domain.Release) automation.Decided {
	p := music.ProfileOrDefault(sc.artist.ProfileKey)
	t := music.Target{Artist: sc.artist, Album: sc.album, Current: sc.cur, Context: s.context(ctx, sc, p, rel),
		Released: music.IsReleased(sc.album, s.d.Now())}
	return automation.NewDecided(rel, music.Decide(t, p, rel))
}

func (s *Service) request(sc scope, origin domain.SearchOrigin) domain.SearchRequest {
	return music.AlbumRequest(sc.artist, sc.album, origin)
}

// run performs one automatic album search and grabs the best accepted release.
func (s *Service) run(ctx context.Context, sc scope, origin domain.SearchOrigin) automation.Summary {
	ds, sum := s.ops().Collect(ctx, sc, s.request(sc, origin), automation.NopEmitter)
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
	return s.ops().Search(ctx, id, origin)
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
	return s.ops().Interactive(ctx, albumID, em)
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
	return s.ops().GrabRelease(ctx, albumID, releaseID, confirm, to)
}

// DecideRelease decides a release from a recent search for an album exactly
// as a grab of it would, without sending anything.
func (s *Service) DecideRelease(ctx context.Context, albumID int64, releaseID string) (automation.Decided, error) {
	return s.ops().DecideRelease(ctx, albumID, releaseID)
}
