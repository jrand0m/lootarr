// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package mcp

import (
	"github.com/jrand0m/lootarr/internal/automation"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/music"
	"github.com/jrand0m/lootarr/internal/musicauto"
	"github.com/jrand0m/lootarr/internal/queue"
	"github.com/jrand0m/lootarr/internal/rescuer"
	"github.com/jrand0m/lootarr/internal/rotator"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/tv"
	"github.com/jrand0m/lootarr/internal/tvauto"
)

// The structured results of the tools. Every tool declares the schema of
// its result type as outputSchema.

// ActionOut answers a download or client control action.
type ActionOut struct {
	Action   string `json:"action"`
	Sent     bool   `json:"sent"`
	Recorded bool   `json:"recorded,omitempty"` // shadow mode: recorded instead of sent
	Reason   string `json:"reason,omitempty"`
	On       *bool  `json:"on,omitempty"` // toggle_alt_speed: whether the alternative limits are on
}

// DownloadersOut lists the download clients.
type DownloadersOut struct {
	Downloaders []queue.ClientView `json:"downloaders"`
}

// TestOut is a passed client test.
type TestOut struct {
	Downloader string `json:"downloader"`
	OK         bool   `json:"ok"`
}

// IndexerTestOut is a passed indexer test.
type IndexerTestOut struct {
	Indexer string `json:"indexer"`
	OK      bool   `json:"ok"`
}

// GrabOut answers a manual grab.
type GrabOut struct {
	Sent     bool            `json:"sent"`
	Recorded bool            `json:"recorded,omitempty"`
	Grab     *domain.Grab    `json:"grab,omitempty"`
	Release  *domain.Release `json:"release,omitempty"` // the release recorded in shadow mode
	Decision domain.Decision `json:"decision"`
}

// AddURLOut answers add_download_url.
type AddURLOut struct {
	Sent     bool         `json:"sent"`
	Recorded bool         `json:"recorded,omitempty"`
	Grab     *domain.Grab `json:"grab,omitempty"`
	Items    int          `json:"items"`
}

// MonitoredOut answers set_monitored.
type MonitoredOut struct {
	Kind      domain.MediaKind `json:"kind"`
	Monitored bool             `json:"monitored"`
	Changed   string           `json:"changed"`
}

// StartedOut answers a command started in the background.
type StartedOut struct {
	Started bool             `json:"started"`
	Kind    domain.MediaKind `json:"kind"`
	Mode    domain.KindMode  `json:"mode,omitempty"`
	ID      int64            `json:"id,omitempty"`
}

// MovieItemOut is get_item for a movie.
type MovieItemOut struct {
	Movie domain.Movie         `json:"movie"`
	Files []domain.LibraryFile `json:"files"`
}

// SeriesItemOut is get_item for a series, with one season's episodes when
// asked.
type SeriesItemOut struct {
	Series   tv.Summary       `json:"series"`
	Seasons  []tv.SeasonView  `json:"seasons"`
	Episodes []tv.EpisodeView `json:"episodes,omitempty"`
}

// CalendarOut is get_calendar.
type CalendarOut struct {
	From     string            `json:"from"`
	To       string            `json:"to"`
	Episodes []tv.CalendarItem `json:"episodes"`
	Movies   []MovieDate       `json:"movies"`
}

// HealthOut is get_health.
type HealthOut struct {
	Integrations []domain.IntegrationHealth           `json:"integrations"`
	RootFolders  []domain.RootFolder                  `json:"rootFolders"`
	Modes        map[domain.MediaKind]domain.KindMode `json:"modes"`
	// Link opens the web UI's health page; set only with server.publicUrl.
	Link string `json:"link,omitempty"`
}

// ReleasesOut is search_releases: each release with its decision.
type ReleasesOut struct {
	Summary  automation.Summary `json:"summary"`
	Releases []any              `json:"releases"` // automation.Decided
	Omitted  int                `json:"omitted"`
	Errors   []string           `json:"errors"`
}

// ProfilesOut is list_profiles.
type ProfilesOut struct {
	Profiles         []ProfileView            `json:"profiles"`
	MetadataProfiles []domain.MetadataProfile `json:"metadataProfiles,omitempty"`
}

// RootFoldersOut is list_root_folders.
type RootFoldersOut struct {
	RootFolders []domain.RootFolder `json:"rootFolders"`
}

// FindOut is find_media.
type FindOut struct {
	Candidates []Candidate `json:"candidates"`
	Notes      []string    `json:"notes,omitempty"`
}

// CancelOut is cancel_request.
type CancelOut struct {
	Status           Status `json:"status"`
	RemovedDownloads int    `json:"removedDownloads"`
}

// toolOutputs are the output schemas by tool.
func toolOutputs() map[string]schema {
	action, status := outputOf[ActionOut](), outputOf[Status]()
	out := map[string]schema{
		"find_media": outputOf[FindOut](), "get_media_details": outputOf[MediaDetails](), "request_movie": status, "request_show": status, "request_music": status,
		"request_book": status, "request_status": status, "cancel_request": outputOf[CancelOut](),
		"search_library": outputOf[page[LibraryItem]](), "get_item": itemOutput(), "list_wanted": wantedOutput(),
		"get_calendar": outputOf[CalendarOut](), "get_history": outputOf[page[store.HistoryEntry]](),
		"get_health": outputOf[HealthOut](), "search_releases": releasesOutput(), "list_profiles": outputOf[ProfilesOut](),
		"list_root_folders": outputOf[RootFoldersOut](), "set_monitored": outputOf[MonitoredOut](),
		"start_search": outputOf[StartedOut](), "rescan_item": outputOf[StartedOut](),
		"list_downloaders": outputOf[DownloadersOut](), "get_queue": outputOf[page[store.StoredDownload]](),
		"list_client_torrents": outputOf[ClientTorrentsOut](),
		"get_download":         outputOf[queue.Detail](), "test_downloader": outputOf[TestOut](),
		"test_indexer": outputOf[IndexerTestOut](), "check_root_folders": outputOf[RootFoldersOut](),
		"grab_release": outputOf[GrabOut](), "add_download_url": outputOf[AddURLOut](),
		"list_plugins":           outputOf[PluginsOut](),
		"list_profile_providers": outputOf[ProvidersOut](),
		"get_federation_status":  outputOf[FederationOut](),
		"downplay_stalled":       outputOf[rotator.DownplayResult](),
		"list_priorities":        outputOf[rescuer.Listing](),
		"prioritize_download":    outputOf[PrioritizeOut](),
		"stop_priority":          outputOf[StopOut](),
		"answer_priority":        outputOf[rescuer.Answered](),
		"list_priority_releases": outputOf[rescuer.ReleasePage](),
		"grab_priority_release":  outputOf[rescuer.Picked](),
	}
	for _, name := range []string{"set_download_priority", "set_download_category", "remove_download", "set_speed_limits",
		"toggle_alt_speed", "pause_download", "resume_download", "recheck_download", "reannounce_download", "retry_import",
		"pause_all", "resume_all"} {
		out[name] = action
	}
	return out
}

func itemOutput() schema {
	return oneOfOutputs(outputOf[MovieItemOut](), outputOf[SeriesItemOut](), outputOf[music.Detail](), outputOf[music.AlbumDetail]())
}

// wantedOutput is a page of the kind's wanted entries.
func wantedOutput() schema {
	s := outputOf[page[any]]()
	s["properties"].(map[string]schema)["items"] = schema{"type": "array", "items": schema{"anyOf": []any{
		outputOf[automation.Entry](), outputOf[tvauto.Entry](), outputOf[musicauto.Entry]()}}}
	return s
}

func releasesOutput() schema {
	s := outputOf[ReleasesOut]()
	s["properties"].(map[string]schema)["releases"] = schema{"type": "array", "items": outputOf[automation.Decided]()}
	return s
}
