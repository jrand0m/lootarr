// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"context"
	"errors"
	"slices"

	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/nice"
	"github.com/jrand0m/lootarr/internal/queue"
	"github.com/jrand0m/lootarr/internal/rescue"
	"github.com/jrand0m/lootarr/internal/rescuer"
	"github.com/jrand0m/lootarr/internal/rotator"
	"github.com/jrand0m/lootarr/internal/scheduler"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/tvauto"
)

// The rescue of prioritised downloads: the rescuer searches and grabs
// through each kind's automation and moves client queues through the
// rotator.

func (a *App) newRescuer() *rescuer.Service {
	return rescuer.New(rescuer.Deps{Store: a.d.Store.Priorities(), Mover: a.Rotator, Queue: rescueQueue{a}, Kinds: rescueKinds{a},
		Modes: domain.Modes(a.mode), Jobs: a.d.Jobs, Pub: a.d.Bus, Max: func() int { return a.d.Config().PriorityMax }, Storage: a.away, Log: a.d.Log})
}

// rescued is what the rotator keeps for the rescue (the rescuer is built
// after the rotator).
func (a *App) rescued() map[int64]rotator.Mark {
	if a.Rescuer == nil {
		return nil
	}
	return a.Rescuer.Rescued()
}

func (a *App) rescueJobs() []scheduler.Job {
	return []scheduler.Job{{Name: rescuer.Job, Interval: rescuer.Interval, Run: a.Rescuer.Tick}}
}

// rescueQueue reads lootarr's downloads for the rescue.
type rescueQueue struct{ a *App }

func (q rescueQueue) Download(ctx context.Context, id int64) (store.StoredDownload, bool, error) {
	return q.a.d.Store.Queue().Download(ctx, id)
}

func (q rescueQueue) Unfinished(ctx context.Context) ([]store.StoredDownload, error) {
	return q.a.d.Store.Queue().Downloads(ctx, domain.StateQueued, domain.StateDownloading, domain.StateStalled)
}

// Level is the quality level its grab was decided at.
func (q rescueQueue) Level(ctx context.Context, d store.StoredDownload) (rescue.Level, error) {
	g, _, err := q.a.Queue.GrabOf(ctx, d)
	return rescue.LevelOf(d.Kind, g.Decision), err
}

// Supersede removes the loser of a race with its files: no blocklist, no
// new search.
func (q rescueQueue) Supersede(ctx context.Context, id int64, by string) error {
	return q.a.Queue.RemoveAs(ctx, id, domain.ActorAutomation, by, queue.CauseSuperseded, queue.RemoveOptions{DeleteFiles: true})
}

// rescueKinds searches and grabs a rescue unit through its kind.
type rescueKinds struct{ a *App }

var errNoRescueKind = errors.New("downloads of this kind cannot be rescued")

// Unit is what a download is a copy of: a movie, an album, an episode, or a
// season pack (with every season it covers).
func (k rescueKinds) Unit(ctx context.Context, d store.StoredDownload) (rescue.Unit, domain.EventItem, error) {
	if len(d.Links) == 0 {
		return rescue.Unit{}, domain.EventItem{}, errNoRescueKind
	}
	first := d.Links[0].Item
	switch d.Kind {
	case domain.KindMovie:
		return rescue.Unit{Kind: d.Kind, MovieID: first.ID}, k.a.itemTitles(ctx, []domain.ItemRef{first})[0], nil
	case domain.KindMusic:
		return rescue.Unit{Kind: d.Kind, AlbumID: first.ID}, k.a.itemTitles(ctx, []domain.ItemRef{first})[0], nil
	case domain.KindTV:
		return k.tvUnit(ctx, d)
	}
	return rescue.Unit{}, domain.EventItem{}, errNoRescueKind
}

// tvUnit is an episode, or the season pack of the linked episodes' series.
func (k rescueKinds) tvUnit(ctx context.Context, d store.StoredDownload) (rescue.Unit, domain.EventItem, error) {
	var seasons []int
	var u rescue.Unit
	for _, l := range d.Links {
		e, err := k.a.TV.Episode(ctx, l.Item.ID)
		if err != nil {
			return rescue.Unit{}, domain.EventItem{}, err
		}
		if !slices.Contains(seasons, e.Season) {
			seasons = append(seasons, e.Season)
		}
		u = rescue.Unit{Kind: domain.KindTV, SeriesID: e.SeriesID, Season: e.Season, EpisodeID: e.ID}
	}
	if len(d.Links) == 1 {
		return u, k.a.tvItem(ctx, d.Links[0].Item), nil
	}
	slices.Sort(seasons)
	u = rescue.Unit{Kind: domain.KindTV, SeriesID: u.SeriesID, Season: seasons[0]}
	if len(seasons) > 1 {
		u.Seasons = seasons
	}
	return u, k.a.tvItem(ctx, domain.ItemRef{Kind: domain.KindTV, ID: u.SeriesID, Variant: domain.VariantSeries}), nil
}

// Search runs the unit's interactive search, asking the indexers anew when
// fresh, and decides every release as a replacement of the download.
func (k rescueKinds) Search(ctx context.Context, u rescue.Unit, replaces int64, fresh bool) ([]automation.Decided, automation.Summary, error) {
	ctx = nice.WithFresh(automation.WithReplaces(ctx, replaces), fresh)
	var c collected
	var sum automation.Summary
	var err error
	switch {
	case u.Kind == domain.KindMovie:
		sum, err = k.a.Automation.Interactive(ctx, u.MovieID, &c)
	case u.Kind == domain.KindMusic:
		sum, err = k.a.MusicAuto.Interactive(ctx, u.AlbumID, &c)
	case u.Kind == domain.KindTV && u.EpisodeID != 0:
		sum, err = k.a.TVAuto.InteractiveEpisode(ctx, u.EpisodeID, &c)
	case u.Kind == domain.KindTV:
		sum, err = k.a.TVAuto.InteractiveSeason(ctx, u.SeriesID, u.Season, &c)
	default:
		err = errNoRescueKind
	}
	return c.ds, sum, err
}

// Grab sends a release as the hinted grab of the unit.
func (k rescueKinds) Grab(ctx context.Context, u rescue.Unit, rel domain.Release, h automation.HintGrab) (domain.Grab, automation.Decided, error) {
	switch u.Kind {
	case domain.KindMovie:
		return k.a.Automation.GrabHinted(ctx, u.MovieID, rel, h)
	case domain.KindMusic:
		return k.a.MusicAuto.GrabHinted(ctx, u.AlbumID, rel, h)
	case domain.KindTV:
		return k.a.TVAuto.GrabHinted(ctx, tvauto.Unit{SeriesID: u.SeriesID, Season: u.Season, EpisodeID: u.EpisodeID}, rel, h)
	}
	return domain.Grab{}, automation.Decided{}, errNoRescueKind
}

// collected keeps the decided releases a search streams.
type collected struct{ ds []automation.Decided }

func (c *collected) Record(v any) error {
	if d, ok := v.(automation.Decided); ok {
		c.ds = append(c.ds, d)
	}
	return nil
}

func (c *collected) Error(string, error) error { return nil }
