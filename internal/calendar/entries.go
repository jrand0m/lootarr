// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package calendar joins the episodes airing and the movie release dates
// of a window into one list with each entry's status, for the calendar
// screen and the iCalendar feed.
package calendar

import (
	"fmt"
	"sort"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/movies"
	"github.com/jrand0m/lootarr/internal/tv"
)

// Status is where a calendar entry stands.
type Status string

const (
	StatusHasFile      Status = "has_file"
	StatusQueued       Status = "queued"
	StatusNotAvailable Status = "not_available"
	StatusWanted       Status = "wanted"
)

// Date types: an episode airs; a movie has three release dates.
const (
	Airs            = "airs"
	InCinemas       = "inCinemas"
	DigitalRelease  = "digital"
	PhysicalRelease = "physical"
)

// StatusOf is the first that holds: on disk, in a live download, not out
// yet, else wanted (pure).
func StatusOf(hasFile, queued, available bool) Status {
	switch {
	case hasFile:
		return StatusHasFile
	case queued:
		return StatusQueued
	case !available:
		return StatusNotAvailable
	}
	return StatusWanted
}

// Parent is the series of an episode entry.
type Parent struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
}

// Entry is one episode airing or one movie release date.
type Entry struct {
	ID         string           `json:"id"`
	Kind       domain.MediaKind `json:"kind"`
	Item       domain.ItemRef   `json:"item"`
	Parent     *Parent          `json:"parent,omitempty"`
	Title      string           `json:"title"`
	Detail     string           `json:"detail"`
	At         time.Time        `json:"at"`
	AllDay     bool             `json:"allDay"`
	DateType   string           `json:"dateType"`
	Status     Status           `json:"status"`
	RuntimeMin int              `json:"runtimeMin,omitempty"`
}

// Release is one movie release date.
type Release struct {
	DateType string
	At       time.Time
}

// MovieReleases are a movie's release dates in [from, to), in cinemas
// first, each at midnight UTC of its date (pure).
func MovieReleases(m domain.Movie, from, to time.Time) []Release {
	var out []Release
	for _, r := range []struct {
		name string
		at   *time.Time
	}{{InCinemas, m.InCinemas}, {DigitalRelease, m.Digital}, {PhysicalRelease, m.Physical}} {
		if r.at == nil {
			continue
		}
		u := r.at.UTC()
		at := time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
		if !at.Before(from) && at.Before(to) {
			out = append(out, Release{DateType: r.name, At: at})
		}
	}
	return out
}

// Input is what Build joins: the episodes airing in the window (monitored
// series), the movies with a release date in it and the items live
// downloads cover, per kind.
type Input struct {
	Episodes []tv.CalendarItem
	Movies   []domain.Movie
	Live     map[domain.MediaKind]map[int64]bool
	From, To time.Time
	Now      time.Time
}

// Build lists the monitored episodes and the monitored movies' release
// dates, ordered by time, then episodes before movies, then item id (pure).
func Build(in Input) []Entry {
	out := make([]Entry, 0, len(in.Episodes)+len(in.Movies))
	for _, it := range in.Episodes {
		if it.Episode.Monitored {
			out = append(out, episodeEntry(it, in))
		}
	}
	for _, m := range in.Movies {
		if m.Monitored {
			out = append(out, movieEntries(m, in)...)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return before(out[i], out[j]) })
	return out
}

func before(a, b Entry) bool {
	if !a.At.Equal(b.At) {
		return a.At.Before(b.At)
	}
	if a.Kind != b.Kind {
		return a.Kind == domain.KindTV
	}
	return a.Item.ID < b.Item.ID
}

func episodeEntry(it tv.CalendarItem, in Input) Entry {
	e := it.Episode.Episode
	detail := e.Code()
	if e.Title != "" {
		detail += " · " + e.Title
	}
	return Entry{ID: fmt.Sprintf("episode-%d", e.ID), Kind: domain.KindTV, Item: e.Ref(), Parent: &Parent{ID: it.Series.ID, Title: it.Series.Title},
		Title: it.Series.Title, Detail: detail, At: e.AirAt.UTC(), DateType: Airs, RuntimeMin: e.RuntimeMin,
		Status: StatusOf(e.FileID != 0, in.Live[domain.KindTV][e.ID], tv.IsAvailable(e, in.Now))}
}

func movieEntries(m domain.Movie, in Input) []Entry {
	status := StatusOf(m.FileID != 0, in.Live[domain.KindMovie][m.ID], movies.IsAvailable(m, in.Now))
	var out []Entry
	for _, r := range MovieReleases(m, in.From, in.To) {
		out = append(out, Entry{ID: fmt.Sprintf("movie-%d-%s", m.ID, r.DateType), Kind: domain.KindMovie, Item: m.Ref(), Title: m.Title,
			At: r.At, AllDay: true, DateType: r.DateType, Status: status})
	}
	return out
}
