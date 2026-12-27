// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/peerdl"
	"github.com/jrand0m/lootarr/internal/movies"
	"github.com/jrand0m/lootarr/internal/music"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/rules"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/tv"
)

// Deps are the parts the federation runs on. Every port is a small
// interface the app implements over the real modules and tests fake.
type Deps struct {
	// Config is the live federation section.
	Config func() config.Federation
	// Store holds the replication tables; only the worker writes them.
	Store store.Federation
	// Bus publishes federation events and the item events of applied changes.
	Bus Publisher
	// Health records each peer's reachability and configuration problems.
	Health Health
	// HTTP returns the client for calls to one peer.
	HTTP func(peer string) Doer
	// Clock is the time source and timer factory; nil uses the wall clock.
	Clock Clock
	// LookupIP resolves a peer host for the private-network check of an
	// http address; nil uses the system resolver.
	LookupIP func(host string) ([]net.IP, error)

	Movies   Movies
	TV       TV
	Music    Music
	Profiles Profiles
	// Modes are the media-kind modes: a disabled kind is merged, never applied.
	Modes domain.Modes
	// Storage says whether a kind's library and the staging folder are
	// there, Confirm the same after a fresh look, and ReturnedAt when they
	// were last back; nil means the storage never goes away.
	Storage    domain.Storage
	Confirm    domain.StorageNow
	ReturnedAt domain.StorageReturn
	// Search runs the kinds' normal and hinted searches.
	Search Searcher

	// Indexers, Queue, Library and Searches serve download hints and peer
	// transfers.
	Indexers Indexers
	Queue    Queue
	Library  Library
	Searches Searches
	// Roots lists the root folders of a kind; files are served only from
	// inside them.
	Roots func(domain.MediaKind) []string
	// TransferClock paces uploads and peer downloads; nil uses the system clock.
	TransferClock peerdl.Clock
	// FreeSpace reports the bytes free at a path (0 when unknown); nil starts
	// peer transfers without checking for room.
	FreeSpace func(path string) int64
	// TransferStaging opens a peer download's folder; nil writes to disk.
	TransferStaging func(folder string) peerdl.Staging
	// Rules runs the rule that removes a stalled download once a peer's
	// copy is imported (see PeerFallbackRule); nil leaves it in place.
	Rules Rules

	Log *slog.Logger
}

// Publisher is the event bus.
type Publisher interface {
	Publish(domain.Event) (domain.Event, error)
}

// Health is the integration health registry.
type Health interface {
	OK(ref domain.IntegrationRef)
	Fail(ref domain.IntegrationRef, class, msg string)
}

// Doer sends one HTTP request (the shared client scoped to a peer).
type Doer interface {
	Do(*http.Request) (*http.Response, error)
}

// Clock tells the time and arms timers; tests drive it by hand.
type Clock interface {
	Now() time.Time
	AfterFunc(d time.Duration, f func()) Timer
}

// Timer is an armed AfterFunc.
type Timer interface {
	Stop() bool
}

// Movies is the movie library service.
type Movies interface {
	Get(ctx context.Context, id int64) (domain.Movie, error)
	Each(ctx context.Context, fn func(domain.Movie) error) error
	Add(ctx context.Context, req movies.AddRequest) (domain.Movie, bool, error)
	Update(ctx context.Context, id int64, p movies.Patch) (domain.Movie, error)
}

// TV is the TV library service (seasons read through the app).
type TV interface {
	Series(ctx context.Context, id int64) (domain.Series, error)
	Seasons(ctx context.Context, seriesID int64) ([]domain.Season, error)
	Episodes(ctx context.Context, seriesID int64) ([]domain.Episode, error)
	Episode(ctx context.Context, id int64) (domain.Episode, error)
	EachSeries(ctx context.Context, fn func(domain.Series) error) error
	Add(ctx context.Context, req tv.AddRequest) (domain.Series, bool, error)
	Update(ctx context.Context, id int64, p tv.Patch) (domain.Series, error)
	SetSeasonMonitored(ctx context.Context, id int64, season int, monitored bool) error
	SetEpisodesMonitored(ctx context.Context, ids []int64, monitored bool) (int, error)
}

// Music is the music library service.
type Music interface {
	Artist(ctx context.Context, id int64) (domain.Artist, error)
	Album(ctx context.Context, id int64) (domain.Album, error)
	Albums(ctx context.Context, artistID int64) ([]domain.Album, error)
	EachArtist(ctx context.Context, fn func(domain.Artist) error) error
	Add(ctx context.Context, req music.AddRequest) (domain.Artist, bool, error)
	Update(ctx context.Context, id int64, p music.Patch) (domain.Artist, error)
	SetAlbumsMonitored(ctx context.Context, ids []int64, monitored bool) (int, error)
	SetEditionLock(ctx context.Context, albumID int64, editionMBID string) error
}

// Profiles knows this node's quality profiles per kind.
type Profiles interface {
	Known(kind domain.MediaKind, key string) bool
	Default(kind domain.MediaKind) string
}

// Searcher runs the kinds' searches. A target is a movie, an album, an
// episode, or a series with a season number for a season pack.
type Searcher interface {
	// Search requests the kind's normal automatic search of a library item
	// (movie, series or artist).
	Search(ctx context.Context, item domain.ItemRef) error
	// SearchOne runs the kind's normal search request against one indexer.
	SearchOne(ctx context.Context, t Target, indexer domain.ObjectKey) ([]domain.Release, error)
	// GrabHinted decides on a hinted release and grabs it when accepted.
	GrabHinted(ctx context.Context, t Target, h HintedRelease) (Decision, error)
	// DecideHinted decides on a hinted release without grabbing it.
	DecideHinted(ctx context.Context, t Target, h HintedRelease) (Decision, error)
}

// Target is the wanted unit a hinted search or grab is for.
type Target struct {
	Item   domain.ItemRef // movie, album or episode; a series for a season pack
	Season int            // season pack number when Item is a series
}

// HintedRelease is a release a peer's hint points at.
type HintedRelease struct {
	Release    domain.Release
	Payload    *plugin.Payload  // set when the release comes with its own payload
	Replaces   int64            // a stalled download this grab supersedes
	Downloader domain.ObjectKey // forced downloader ("" = the usual choice)
}

// Decision is the outcome of deciding on a hinted release.
type Decision struct {
	Accepted bool
	Reasons  []string
}

// IndexerIdentity is a running indexer as hints name it.
type IndexerIdentity struct {
	Key      domain.ObjectKey
	Def      string // definition id, or <plugin>@<host> for generic plugins
	Public   bool   // declared public tracker
	Trackers []string
}

// Indexers lists the running indexers' identities.
type Indexers interface {
	Identities() []IndexerIdentity
	// Trackers lists the public trackers a magnet built for a declared-public
	// definition may name; nil for any other definition.
	Trackers(def string) []string
}

// Queue reads downloads and their grabs and removes downloads.
type Queue interface {
	Get(ctx context.Context, id int64) (store.StoredDownload, error)
	Grab(ctx context.Context, id int64) (domain.Grab, bool, error)
	Remove(ctx context.Context, id int64, cause string, deleteFiles, blocklist bool) error
}

// Library reads imported files.
type Library interface {
	FilesOf(ctx context.Context, item domain.ItemRef) ([]domain.LibraryFile, error)
	File(ctx context.Context, id int64) (domain.LibraryFile, bool, error)
}

// Searches reads an item's search state.
type Searches interface {
	State(ctx context.Context, item domain.ItemRef) (domain.SearchState, error)
}

// Rules applies a registered rule to one candidate.
type Rules interface {
	Apply(ctx context.Context, id string, c rules.Candidate) (store.RuleAction, error)
}
