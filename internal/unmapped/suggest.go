// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package unmapped

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/movies"
	"github.com/jrand0m/lootarr/internal/music"
	"github.com/jrand0m/lootarr/internal/parse"
)

// MaxSuggestions is how many guesses an entry keeps.
const MaxSuggestions = 3

// File is one media file to suggest items for.
type File struct {
	Root  string
	Kind  domain.MediaKind
	Path  string
	Alone bool // the only media file in its folder
}

// rank orders confidences, best first.
var rank = map[domain.Confidence]int{domain.ConfidenceHigh: 3, domain.ConfidenceMedium: 2, domain.ConfidenceLow: 1}

// Suggest guesses which library items a file belongs to from its file and
// folder names: at most three adoptable suggestions, best first; ties
// prefer items without a file, then the label.
func (ix *Index) Suggest(f File) []domain.Suggestion {
	var out []domain.Suggestion
	switch f.Kind {
	case domain.KindMovie:
		out = ix.suggestMovie(f)
	case domain.KindTV:
		out = ix.suggestEpisodes(f)
	case domain.KindMusic:
		out = ix.suggestTracks(f)
	}
	slices.SortStableFunc(out, better)
	if len(out) > MaxSuggestions {
		out = out[:MaxSuggestions]
	}
	return out
}

func better(a, b domain.Suggestion) int {
	if d := rank[b.Confidence] - rank[a.Confidence]; d != 0 {
		return d
	}
	if a.HasFile != b.HasFile {
		if a.HasFile {
			return 1
		}
		return -1
	}
	if c := strings.Compare(a.Label, b.Label); c != 0 {
		return c
	}
	return int(firstID(a) - firstID(b))
}

func firstID(s domain.Suggestion) int64 {
	if len(s.Items) == 0 {
		return 0
	}
	return s.Items[0].Ref.ID
}

// stem is a file name without its extension.
func stem(path string) string {
	name := filepath.Base(path)
	return strings.TrimSuffix(name, filepath.Ext(name))
}

// folders are the folder names between the root and the file, outermost first.
func folders(f File) []string {
	rel, err := filepath.Rel(f.Root, filepath.Dir(f.Path))
	if err != nil || rel == "." {
		return nil
	}
	return strings.Split(rel, string(filepath.Separator))
}

// demote marks the high suggestions of a crowded match as medium: several
// items fit equally well.
func demote(out []domain.Suggestion, why string) []domain.Suggestion {
	high := 0
	for _, s := range out {
		if s.Confidence == domain.ConfidenceHigh {
			high++
		}
	}
	if high < 2 {
		return out
	}
	for i := range out {
		if out[i].Confidence == domain.ConfidenceHigh {
			out[i].Confidence, out[i].Reasons = domain.ConfidenceMedium, append(out[i].Reasons, why)
		}
	}
	return out
}

// ── movies ─────────────────────────────────────────────────────────────────

// suggestMovie matches the file name, then its folder's name; a file in a
// movie's own folder whose names match nothing is a low guess for it.
func (ix *Index) suggestMovie(f File) []domain.Suggestion {
	best := map[int]domain.Suggestion{}
	ix.moviesNamed(parse.ParseRelease(stem(f.Path)), "title matches", best)
	if dirs := folders(f); len(dirs) > 0 {
		ix.moviesNamed(parse.ParseRelease(dirs[len(dirs)-1]), "folder matches", best)
	}
	if len(best) == 0 {
		if i, ok := ix.owner(f.Path, domain.KindMovie); ok {
			best[i] = movieSuggestion(ix.movies[i], domain.ConfidenceLow, "in the item's folder")
		}
	}
	out := make([]domain.Suggestion, 0, len(best))
	for _, s := range best {
		out = append(out, s)
	}
	return demote(out, "several movies match")
}

// moviesNamed adds the movies a parsed name names, keeping each movie's best guess.
func (ix *Index) moviesNamed(p parse.ParsedRelease, why string, best map[int]domain.Suggestion) {
	for _, i := range ix.movieMatches(p) {
		conf, reasons := yearFit(p.Year, ix.movies[i].Year)
		if conf == domain.ConfidenceNone {
			continue
		}
		s := movieSuggestion(ix.movies[i], conf, append([]string{why}, reasons...)...)
		if old, ok := best[i]; !ok || rank[conf] > rank[old.Confidence] {
			best[i] = s
		}
	}
}

func (ix *Index) movieMatches(p parse.ParsedRelease) []int {
	var out []int
	for _, t := range p.Titles {
		for _, i := range ix.movieKeys[movies.Normalize(t)] {
			if !slices.Contains(out, i) {
				out = append(out, i)
			}
		}
	}
	return out
}

// yearFit is how well a stated year fits the item's: equal is high, one
// off or unknown is medium, further off is no match.
func yearFit(y parse.Field[int], want int) (domain.Confidence, []string) {
	switch {
	case !y.Known || want == 0:
		return domain.ConfidenceMedium, []string{"year unknown"}
	case y.Value == want:
		return domain.ConfidenceHigh, []string{"year " + strconv.Itoa(want)}
	case y.Value == want-1 || y.Value == want+1:
		return domain.ConfidenceMedium, []string{"year off by one"}
	}
	return domain.ConfidenceNone, nil
}

func movieSuggestion(m domain.Movie, c domain.Confidence, reasons ...string) domain.Suggestion {
	label := m.Title
	if m.Year > 0 {
		label = fmt.Sprintf("%s (%d)", m.Title, m.Year)
	}
	return domain.Suggestion{Items: []domain.EventItem{m.EventItem()}, Label: label, Confidence: c, Reasons: reasons, HasFile: m.FileID != 0}
}

// ── episodes ───────────────────────────────────────────────────────────────

var leadingNumber = regexp.MustCompile(`^(\d{1,3})(?:\D|$)`)

// episodeAddress is the season and episode numbers a file name states,
// taking the season from a "Season 01" folder when the name holds only a
// number.
func episodeAddress(f File, p parse.ParsedRelease) (int, []int, bool) {
	if p.Episode.Kind == parse.EpisodeStandard && len(p.Episode.Seasons) == 1 {
		return p.Episode.Seasons[0], p.Episode.Episodes, true
	}
	dirs := folders(f)
	m := leadingNumber.FindStringSubmatch(stem(f.Path))
	if m == nil || len(dirs) == 0 {
		return 0, nil, false
	}
	season := parse.ParseRelease(dirs[len(dirs)-1]).Episode
	if season.Kind != parse.EpisodeSeason || len(season.Seasons) != 1 {
		return 0, nil, false
	}
	n, _ := strconv.Atoi(m[1])
	return season.Seasons[0], []int{n}, true
}

// suggestEpisodes matches a series by the file's title (high) or by its
// folders (medium) and keeps it when every named episode exists.
func (ix *Index) suggestEpisodes(f File) []domain.Suggestion {
	p := parse.ParseRelease(stem(f.Path))
	season, numbers, ok := episodeAddress(f, p)
	if !ok {
		return nil
	}
	series, conf, why := ix.seriesOf(f, p)
	var out []domain.Suggestion
	for _, i := range series {
		if s, ok := episodeSuggestion(ix.series[i], season, numbers, conf, why); ok {
			out = append(out, s)
		}
	}
	return demote(out, "several series match")
}

// seriesOf finds the series a file belongs to: by the title in its name, else
// by a folder named after a series, else by the series' own folder.
func (ix *Index) seriesOf(f File, p parse.ParsedRelease) ([]int, domain.Confidence, string) {
	if hit := ix.seriesNamed(p.Titles, p.Year); len(hit) > 0 {
		return hit, domain.ConfidenceHigh, "title matches"
	}
	for _, d := range folders(f) {
		fp := parse.ParseRelease(d)
		if hit := ix.seriesNamed(fp.Titles, fp.Year); len(hit) > 0 {
			return hit, domain.ConfidenceMedium, "series folder"
		}
	}
	if i, ok := ix.owner(f.Path, domain.KindTV); ok {
		return []int{i}, domain.ConfidenceMedium, "in the series folder"
	}
	return nil, domain.ConfidenceNone, ""
}

func (ix *Index) seriesNamed(titles []string, year parse.Field[int]) []int {
	var out []int
	for _, t := range titles {
		for _, i := range ix.seriesKeys[movies.Normalize(t)] {
			s := ix.series[i].series
			if year.Known && s.Year > 0 && (year.Value-s.Year > 1 || s.Year-year.Value > 1) {
				continue
			}
			if !slices.Contains(out, i) {
				out = append(out, i)
			}
		}
	}
	return out
}

// episodeSuggestion holds every named episode of the series, or nothing
// when one of them is not in the library.
func episodeSuggestion(s seriesEntry, season int, numbers []int, c domain.Confidence, why string) (domain.Suggestion, bool) {
	out := domain.Suggestion{Confidence: c, Reasons: []string{why, episodeCodes(season, numbers)}}
	for _, n := range numbers {
		ep, ok := s.eps[epKey{season, n}]
		if !ok {
			return domain.Suggestion{}, false
		}
		out.Items = append(out.Items, ep.EventItem(s.series.Title))
		out.HasFile = out.HasFile || ep.FileID != 0
	}
	out.Label = s.series.Title + " · " + episodeCodes(season, numbers)
	return out, len(out.Items) > 0
}

// episodeCodes writes S01E02 or S01E02–E03.
func episodeCodes(season int, numbers []int) string {
	code := fmt.Sprintf("S%02dE%02d", season, numbers[0])
	if len(numbers) > 1 {
		code += fmt.Sprintf("–E%02d", numbers[len(numbers)-1])
	}
	return code
}

// ── tracks ─────────────────────────────────────────────────────────────────

var (
	trackName = regexp.MustCompile(`^(?:(\d{1,2})[-.])?(\d{1,3})(?:\s*[-.)_]\s*|\s+)(.*)$`)
	discDir   = regexp.MustCompile(`(?i)^(?:cd|disc|disk)\s*0*(\d{1,2})$`)
)

// trackAddress is the disc, number and title a file name states (disc 0 =
// not stated).
func trackAddress(name string) (disc, number int, title string, ok bool) {
	m := trackName.FindStringSubmatch(name)
	if m == nil {
		return 0, 0, name, false
	}
	disc, _ = strconv.Atoi(m[1])
	number, _ = strconv.Atoi(m[2])
	return disc, number, strings.TrimSpace(m[3]), true
}

// albumFolders splits the folders into the artist folder, the album folder
// and the disc a "CD 2" folder states.
func albumFolders(dirs []string) (artist, album string, disc int) {
	if n := len(dirs); n > 1 {
		if m := discDir.FindStringSubmatch(dirs[n-1]); m != nil {
			disc, _ = strconv.Atoi(m[1])
			dirs = dirs[:n-1]
		}
	}
	switch n := len(dirs); {
	case n >= 2:
		return dirs[n-2], dirs[n-1], disc
	case n == 1:
		return "", dirs[0], disc
	}
	return "", "", disc
}

// suggestTracks matches the album by its folders, then the track by number
// and title; a single file named as its album stands for every track.
func (ix *Index) suggestTracks(f File) []domain.Suggestion {
	artist, folder, disc := albumFolders(folders(f))
	if folder == "" {
		return nil
	}
	var out []domain.Suggestion
	for _, i := range ix.albumsNamed(artist, folder) {
		if s, ok := ix.trackSuggestion(ix.albums[i], f, disc); ok {
			out = append(out, s)
		}
	}
	return demote(out, "several albums match")
}

// albumsNamed are the albums an artist and album folder name.
func (ix *Index) albumsNamed(artist, folder string) []int {
	m := parse.ParseMusic(folder)
	if artist != "" {
		m = parse.ParseMusic(artist + " - " + folder)
		if m.Artist == "" {
			m.Artist = artist
		}
	}
	var out []int
	for _, i := range ix.albumKeys[movies.Normalize(m.Album)] {
		a := ix.albums[i]
		if (m.Artist == "" || music.IsVarious(a.Artist) || music.SameName(m.Artist, a.Artist.Name)) && music.Matches(a.Artist, a.Album, withArtist(m, a)) {
			out = append(out, i)
		}
	}
	return out
}

// withArtist fills in the album's artist when the folders named none.
func withArtist(m parse.MusicRelease, a AlbumItem) parse.MusicRelease {
	if m.Artist == "" {
		m.Artist = a.Artist.Name
	}
	return m
}

// trackSuggestion is the track a file of the album is, or every track for a
// whole-album file.
func (ix *Index) trackSuggestion(a AlbumItem, f File, disc int) (domain.Suggestion, bool) {
	name := stem(f.Path)
	if f.Alone && wholeAlbum(name, a) {
		return albumSuggestion(a), len(a.Tracks) > 0
	}
	d, n, title, ok := trackAddress(name)
	if !ok {
		return domain.Suggestion{}, false
	}
	for _, t := range a.Tracks {
		if t.Number == n && (cmpDisc(d, disc) == 0 || t.Medium == cmpDisc(d, disc)) {
			return trackOf(a, t, title), true
		}
	}
	return domain.Suggestion{}, false
}

func cmpDisc(fromName, fromFolder int) int {
	if fromName != 0 {
		return fromName
	}
	return fromFolder
}

// wholeAlbum reports whether a file's name is its album's ("Album" or
// "Artist - Album").
func wholeAlbum(name string, a AlbumItem) bool {
	n := movies.Normalize(name)
	return n == movies.Normalize(a.Album.Title) || n == movies.Normalize(a.Artist.Name+a.Album.Title) ||
		movies.Normalize(parse.ParseMusic(name).Album) == movies.Normalize(a.Album.Title)
}

func albumSuggestion(a AlbumItem) domain.Suggestion {
	s := domain.Suggestion{Label: a.Artist.Name + " · " + a.Album.Title, Confidence: domain.ConfidenceMedium,
		Reasons: []string{"album folder", "one file for the whole album"}}
	for _, t := range a.Tracks {
		s.Items = append(s.Items, domain.EventItem{Ref: t.Ref(), Title: t.Title})
		s.HasFile = s.HasFile || t.FileID != 0
	}
	return s
}

func trackOf(a AlbumItem, t domain.Track, title string) domain.Suggestion {
	conf, reasons := domain.ConfidenceMedium, []string{"album folder", "track " + strconv.Itoa(t.Number)}
	if movies.Normalize(title) == movies.Normalize(t.Title) {
		conf, reasons = domain.ConfidenceHigh, append(reasons, "title matches")
	}
	return domain.Suggestion{Items: []domain.EventItem{{Ref: t.Ref(), Title: t.Title}}, Confidence: conf, Reasons: reasons,
		Label: fmt.Sprintf("%s · %s · %02d %s", a.Artist.Name, a.Album.Title, t.Number, t.Title), HasFile: t.FileID != 0}
}
