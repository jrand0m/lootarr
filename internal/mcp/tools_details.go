// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package mcp

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/music"
	"github.com/jrand0m/lootarr/internal/plugin"
)

// Rating is one community rating: Value out of Scale, from Votes votes
// (0 when the source does not say).
type Rating struct {
	Source string  `json:"source"`
	Value  float64 `json:"value"`
	Scale  int     `json:"scale"`
	Votes  int     `json:"votes,omitempty"`
}

// SeasonInfo is one season of a series.
type SeasonInfo struct {
	Number       int        `json:"number"`
	Name         string     `json:"name,omitempty"`
	EpisodeCount int        `json:"episodeCount"`
	AirDate      *time.Time `json:"airDate,omitempty"`
	PosterURL    string     `json:"posterUrl,omitempty"`
	Rating       float64    `json:"rating,omitempty"`
}

// EpisodeInfo is one episode of a season.
type EpisodeInfo struct {
	Number  int        `json:"number"`
	Title   string     `json:"title"`
	AirDate *time.Time `json:"airDate,omitempty"`
}

// SeasonDetails is one season with when it aired and its episodes.
type SeasonDetails struct {
	SeasonInfo
	Overview string        `json:"overview,omitempty"`
	AirFrom  *time.Time    `json:"airFrom,omitempty"`
	AirTo    *time.Time    `json:"airTo,omitempty"`
	Episodes []EpisodeInfo `json:"episodes"`
}

// AlbumInfo is one release group of an artist.
type AlbumInfo struct {
	MBID  string `json:"mbid"`
	Title string `json:"title"`
	Year  int    `json:"year,omitempty"`
	Type  string `json:"type,omitempty"`
}

// AlbumDetails is one release group with its genres, rating and tracks.
type AlbumDetails struct {
	AlbumInfo
	Genres     []string `json:"genres,omitempty"`
	Ratings    []Rating `json:"ratings,omitempty"`
	TrackCount int      `json:"trackCount,omitempty"`
	CoverURL   string   `json:"coverUrl,omitempty"`
	Link       string   `json:"link,omitempty"`
}

// MediaDetails is get_media_details: a movie, a series with its seasons or
// an artist with its albums; with season or albumMbid only Season or Album
// is filled.
type MediaDetails struct {
	Kind       domain.MediaKind  `json:"kind"`
	Title      string            `json:"title,omitempty"`
	Year       int               `json:"year,omitempty"`
	Overview   string            `json:"overview,omitempty"`
	RuntimeMin int               `json:"runtimeMin,omitempty"`
	Genres     []string          `json:"genres,omitempty"`
	Directors  []string          `json:"directors,omitempty"` // movies
	Creators   []string          `json:"creators,omitempty"`  // series
	Status     string            `json:"status,omitempty"`
	Network    string            `json:"network,omitempty"`
	IDs        map[string]string `json:"ids,omitempty"`
	PosterURL  string            `json:"posterUrl,omitempty"`
	Link       string            `json:"link,omitempty"`
	Ratings    []Rating          `json:"ratings,omitempty"`
	InLibrary  bool              `json:"inLibrary"`
	LibraryID  int64             `json:"libraryId,omitempty"`
	Seasons    []SeasonInfo      `json:"seasons,omitempty"`
	Albums     []AlbumInfo       `json:"albums,omitempty"`
	ArtistType string            `json:"artistType,omitempty"`
	Country    string            `json:"country,omitempty"`
	BeginYear  int               `json:"beginYear,omitempty"`
	Season     *SeasonDetails    `json:"season,omitempty"`
	Album      *AlbumDetails     `json:"album,omitempty"`
}

type detailArgs struct {
	Kind       string `json:"kind"`
	TMDBID     int64  `json:"tmdbId"`
	TVDBID     int64  `json:"tvdbId"`
	IMDBID     string `json:"imdbId"`
	ArtistMBID string `json:"artistMbid"`
	Season     *int   `json:"season"`
	AlbumMBID  string `json:"albumMbid"`
}

func (s *Service) detailsTool() Tool {
	return Tool{Name: "get_media_details", Title: "Media details", OpenWorld: true,
		Description: "Details of a movie, series or artist at the metadata providers, in the library or not: poster, year, runtime, " +
			"community ratings, a page to verify it, a series' seasons or an artist's albums (studio albums first). With season: one " +
			"season with when it aired and its episodes. With albumMbid: one album with genres, rating and track count.",
		Input: object(map[string]schema{
			"kind":       kindEnum("Media kind."),
			"tmdbId":     integer("Movie or series: TMDB id (from find_media)."),
			"tvdbId":     integer("Series: TVDB id."),
			"imdbId":     str("Movie or series: IMDb id."),
			"artistMbid": str("Music: MusicBrainz id of the artist."),
			"season":     integer("Series: describe this season."),
			"albumMbid":  str("Music: describe this release group."),
		}, "kind"),
		Run: bind(s.mediaDetails)}
}

func (s *Service) mediaDetails(ctx context.Context, in detailArgs) (Result, error) {
	run, ok := map[string]func(context.Context, detailArgs) (MediaDetails, error){
		"movie": s.movieDetails, "tv": s.seriesDetails, "music": s.musicDetails}[in.Kind]
	if !ok {
		return Result{}, invalidArg("kind", "must be movie, tv or music")
	}
	if err := s.usable(domain.MediaKind(in.Kind)); err != nil {
		return Result{}, err
	}
	d, err := run(ctx, in)
	if err != nil {
		return Result{}, err
	}
	return Result{Text: detailsText(d), Data: d}, nil
}

func detailsText(d MediaDetails) string {
	switch {
	case d.Season != nil:
		return fmt.Sprintf("season %d: %d episodes", d.Season.Number, d.Season.EpisodeCount)
	case d.Album != nil:
		return fmt.Sprintf("%s: %d tracks", d.Album.Title, d.Album.TrackCount)
	}
	return fmt.Sprintf("[%s] %s (%d): %d seasons, %d albums", d.Kind, d.Title, d.Year, len(d.Seasons), len(d.Albums))
}

// ── movies ───────────────────────────────────────────────────────────────────

func (s *Service) movieDetails(ctx context.Context, in detailArgs) (MediaDetails, error) {
	term := "imdb:" + in.IMDBID
	if in.TMDBID > 0 {
		term = "tmdb:" + strconv.FormatInt(in.TMDBID, 10)
	} else if in.IMDBID == "" {
		return MediaDetails{}, invalidArg("tmdbId", "give tmdbId or imdbId")
	}
	recs, err := s.d.Movies.Lookup(ctx, term)
	if err != nil || len(recs) == 0 {
		return MediaDetails{}, notFoundOr(err, "no movie "+term)
	}
	r := recs[0]
	id, err := s.movieLibraryID(ctx, r.IDs["tmdb"])
	return MediaDetails{Kind: domain.KindMovie, Title: r.Title, Year: r.Year, Overview: short(r.Overview), RuntimeMin: r.RuntimeMin,
		Genres: r.Genres, Directors: r.Directors, Status: r.Status, IDs: r.IDs, PosterURL: r.PosterURL, Link: verifyLink(domain.KindMovie, "", r.IDs),
		Ratings: tmdbRating(r.Rating, r.Votes), InLibrary: id > 0, LibraryID: id}, err
}

func (s *Service) movieLibraryID(ctx context.Context, tmdb string) (int64, error) {
	var id int64
	err := s.d.Movies.Each(ctx, func(m domain.Movie) error {
		if strconv.FormatInt(m.TMDBID, 10) == tmdb {
			id = m.ID
		}
		return nil
	})
	return id, err
}

// tmdbRating is TMDB's vote average when anyone voted.
func tmdbRating(value float64, votes int) []Rating {
	if votes <= 0 {
		return nil
	}
	return []Rating{{Source: "TMDB", Value: tenth(value), Scale: 10, Votes: votes}}
}

func tenth(v float64) float64 { return math.Round(v*10) / 10 }

// ── series ───────────────────────────────────────────────────────────────────

func seriesIDs(in detailArgs) (map[string]string, error) {
	switch {
	case in.TMDBID > 0:
		return map[string]string{"tmdb": strconv.FormatInt(in.TMDBID, 10)}, nil
	case in.TVDBID > 0:
		return map[string]string{"tvdb": strconv.FormatInt(in.TVDBID, 10)}, nil
	case in.IMDBID != "":
		return map[string]string{"imdb": in.IMDBID}, nil
	}
	return nil, invalidArg("tmdbId", "give tmdbId, tvdbId or imdbId")
}

func (s *Service) seriesDetails(ctx context.Context, in detailArgs) (MediaDetails, error) {
	ids, err := seriesIDs(in)
	if err != nil {
		return MediaDetails{}, err
	}
	if in.Season != nil {
		season, err := s.d.TV.SeasonOf(ctx, ids, *in.Season)
		return MediaDetails{Kind: domain.KindTV, IDs: ids, Season: seasonDetails(season)}, err
	}
	it, err := s.d.TV.Summary(ctx, ids)
	if err != nil {
		return MediaDetails{}, err
	}
	d := MediaDetails{Kind: domain.KindTV, Title: it.Title, Year: it.Year, Overview: short(it.Overview), RuntimeMin: it.RuntimeMin,
		Genres: it.Genres, Creators: it.Creators, Status: it.Status, Network: it.Network, IDs: it.IDs, PosterURL: it.PosterURL,
		Link: verifyLink(domain.KindTV, "", it.IDs), Ratings: tmdbRating(it.Rating, it.Votes), InLibrary: it.LibraryID > 0, LibraryID: it.LibraryID}
	for _, r := range it.Seasons {
		d.Seasons = append(d.Seasons, seasonInfo(r))
	}
	return d, nil
}

func seasonInfo(r plugin.SeasonRecord) SeasonInfo {
	return SeasonInfo{Number: r.Number, Name: r.Name, EpisodeCount: r.EpisodeCount, AirDate: r.AirDate, PosterURL: r.PosterURL,
		Rating: tenth(r.Rating)}
}

func seasonDetails(r plugin.SeasonRecord) *SeasonDetails {
	d := &SeasonDetails{SeasonInfo: seasonInfo(r), Overview: short(r.Overview), Episodes: []EpisodeInfo{}}
	for _, e := range r.Episodes {
		d.Episodes = append(d.Episodes, EpisodeInfo{Number: e.Number, Title: e.Title, AirDate: e.AirAt})
		d.AirFrom, d.AirTo = widen(d.AirFrom, d.AirTo, e.AirAt)
	}
	return d
}

// widen stretches [from, to] over t (nil t changes nothing).
func widen(from, to, t *time.Time) (*time.Time, *time.Time) {
	if t == nil {
		return from, to
	}
	if from == nil || t.Before(*from) {
		from = t
	}
	if to == nil || t.After(*to) {
		to = t
	}
	return from, to
}

// ── music ────────────────────────────────────────────────────────────────────

func (s *Service) musicDetails(ctx context.Context, in detailArgs) (MediaDetails, error) {
	if in.ArtistMBID == "" {
		return MediaDetails{}, invalidArg("artistMbid", "is required")
	}
	ids := map[string]string{"mbid": in.ArtistMBID}
	if in.AlbumMBID != "" {
		al, err := s.d.Music.AlbumInfo(ctx, in.ArtistMBID, in.AlbumMBID)
		return MediaDetails{Kind: domain.KindMusic, IDs: ids, Album: albumDetails(al)}, err
	}
	rec, err := s.d.Music.Discography(ctx, in.ArtistMBID)
	if err != nil {
		return MediaDetails{}, err
	}
	id, err := s.artistLibraryID(ctx, rec.MBID)
	d := MediaDetails{Kind: domain.KindMusic, Title: rec.Name, IDs: ids, Link: verifyLink(domain.KindMusic, "artist", ids),
		InLibrary: id > 0, LibraryID: id, ArtistType: rec.Type, Country: rec.Country, BeginYear: rec.BeginYear}
	ordered := albumOrder(rec.Albums)
	for _, al := range ordered {
		d.Albums = append(d.Albums, albumInfo(al))
	}
	if len(ordered) > 0 && albumRank(ordered[0]) == 0 {
		d.PosterURL = music.CoverURL(ordered[0].MBID) // the newest studio album stands for the artist
	}
	return d, err
}

func (s *Service) artistLibraryID(ctx context.Context, mbid string) (int64, error) {
	var id int64
	err := s.d.Music.EachArtist(ctx, func(a domain.Artist) error {
		if a.MBID == mbid {
			id = a.ID
		}
		return nil
	})
	return id, err
}

// albumRanks put studio albums first, then EPs, then singles; any other
// primary type after them.
var albumRanks = map[domain.AlbumType]int{domain.AlbumTypeAlbum: 0, domain.AlbumTypeEP: 1, domain.AlbumTypeSingle: 2}

// albumRank orders release groups by type; ones with secondary types
// (live, compilations, remixes) go after all plain ones.
func albumRank(a plugin.AlbumRecord) int {
	rank, ok := albumRanks[domain.ParseAlbumType(a.PrimaryType)]
	if !ok {
		rank = len(albumRanks)
	}
	if len(a.SecondaryTypes) > 0 {
		rank += len(albumRanks) + 1
	}
	return rank
}

// albumOrder ranks release groups, newest first within a rank; undated ones
// end their rank (pure).
func albumOrder(albums []plugin.AlbumRecord) []plugin.AlbumRecord {
	out := slices.Clone(albums)
	slices.SortStableFunc(out, func(a, b plugin.AlbumRecord) int {
		return cmp.Or(cmp.Compare(albumRank(a), albumRank(b)), released(b).Compare(released(a)))
	})
	return out
}

// undated stands for a missing first release: older than any date.
var undated time.Time

func released(a plugin.AlbumRecord) time.Time { return *cmp.Or(a.FirstRelease, &undated) }

func albumInfo(a plugin.AlbumRecord) AlbumInfo {
	info := AlbumInfo{MBID: a.MBID, Title: a.Title, Type: strings.Join(append([]string{a.PrimaryType}, a.SecondaryTypes...), " · ")}
	if a.FirstRelease != nil {
		info.Year = a.FirstRelease.Year()
	}
	return info
}

func albumDetails(a music.AlbumInfo) *AlbumDetails {
	d := &AlbumDetails{AlbumInfo: albumInfo(a.AlbumRecord), Genres: a.Genres, TrackCount: a.TrackCount, CoverURL: music.CoverURL(a.MBID),
		Link: verifyLink(domain.KindMusic, "album", map[string]string{"mbid": a.MBID})}
	if a.Votes > 0 {
		d.Ratings = []Rating{{Source: "MusicBrainz", Value: tenth(a.Rating), Scale: 5, Votes: a.Votes}}
	}
	return d
}

// ── verify links ─────────────────────────────────────────────────────────────

// verifyLink is a public page that shows what an id stands for: IMDb, else
// TMDB, for movies and series; MusicBrainz for music ("" when none fits).
func verifyLink(kind domain.MediaKind, level string, ids map[string]string) string {
	switch kind {
	case domain.KindMusic:
		return musicLink(level, ids["mbid"])
	case domain.KindMovie, domain.KindTV:
		return screenLink(kind, ids)
	}
	return ""
}

func musicLink(level, mbid string) string {
	if mbid == "" {
		return ""
	}
	page := "release-group"
	if level == "" || level == "artist" {
		page = "artist"
	}
	return "https://musicbrainz.org/" + page + "/" + url.PathEscape(mbid)
}

var tmdbPages = map[domain.MediaKind]string{domain.KindMovie: "movie", domain.KindTV: "tv"}

func screenLink(kind domain.MediaKind, ids map[string]string) string {
	if imdb := ids["imdb"]; imdb != "" {
		return "https://www.imdb.com/title/" + url.PathEscape(imdb) + "/"
	}
	if tmdb := ids["tmdb"]; tmdb != "" {
		return "https://www.themoviedb.org/" + tmdbPages[kind] + "/" + url.PathEscape(tmdb)
	}
	return ""
}
