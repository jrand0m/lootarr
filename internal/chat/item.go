// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/jrand0m/lootarr/internal/chat/marks"
	"github.com/jrand0m/lootarr/internal/display"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// itemView opens a result: its picture, facts, rating, the page to check
// it, and what it holds (a series' seasons, an artist's albums), paged.
func (c *conv) itemView(ctx context.Context, u abi.ChatUpdate, a action) (abi.ChatMessage, error) {
	if a.Pick == nil || itemFacts[a.Pick.Kind] == nil {
		return c.broken(), nil
	}
	d, err := c.details(ctx, *a.Pick, nil)
	if err != nil {
		return c.unavailable(ctx, u, a, err)
	}
	v := c.view(ctx, u, cmp.Or(d.PosterURL, a.Pick.PosterURL), a)
	v.text(bold(kindPrefix(a.Pick.Kind, c.family) + cmp.Or(d.Title, a.Pick.Title)))
	itemFacts[a.Pick.Kind](v, d)
	if d.InLibrary {
		v.text(plain(marks.Of(c.family, marks.FactLibrary) + " In lootarr"))
	}
	parts[a.Pick.Kind](v, a, d)
	get := a
	get.Kind, get.Get = actGet, &download{What: getAll, Seasons: librarySeasons(d)}
	v.row(v.button(v.mark(marks.ActionDownload)+downloadLabel[a.Pick.Kind], get), v.outside(cmp.Or(d.Link, a.Pick.Link)))
	v.row(v.backButton(a))
	return v.done()
}

// downloadLabel is the label of a result's Download button by kind.
var downloadLabel = map[string]string{"movie": " Download", "tv": " Download all", "music": " Download all"}

// mark is a mark of the view's family.
func (v *view) mark(key string) string { return marks.Of(v.c.family, key) }

// outside is the button opening the page that shows what an item is.
func (v *view) outside(url string) abi.ChatButton { return page(v.mark(marks.NavOutside), url) }

// itemFacts write a result's facts by kind: the subtitle (year · type ·
// how much there is), then the rating, genres, people and the rest.
var itemFacts = map[string]func(*view, details){
	"movie": func(v *view, d details) {
		v.subtitle(d.Year, "Movie", durationOf(d.RuntimeMin))
		v.about(d, d.Directors)
		v.overview(d.Overview)
	},
	"tv": func(v *view, d details) {
		v.subtitle(d.Year, "Series", count(len(d.Seasons), "season"), count(episodeTotal(d.Seasons), "episode"))
		v.about(d, d.Creators)
		v.fact(d.Status, d.Network)
		v.overview(d.Overview)
	},
	"music": func(v *view, d details) {
		v.subtitle(d.BeginYear, d.ArtistType, count(len(d.Albums), "album"), d.Country)
	},
}

// subtitle is a card's line under its name: year · type · how much there
// is; an unknown part is left out.
func (v *view) subtitle(year int, typ string, counts ...string) {
	v.fact(append([]string{yearOf(year), typ}, counts...)...)
}

// about writes a result's rating, genres and the people who made it, a
// line each.
func (v *view) about(d details, people []string) {
	v.fact(ratingText(d.Ratings, v.c.family))
	v.fact(joinFacts(d.Genres...))
	v.fact(strings.Join(people, ", "))
}

// episodeTotal is how many episodes the seasons hold.
func episodeTotal(seasons []seasonInfo) int {
	n := 0
	for _, s := range seasons {
		n += s.EpisodeCount
	}
	return n
}

// parts list what a result holds as buttons, by kind.
var parts = map[string]func(*view, action, details){
	"movie": func(*view, action, details) {},
	"tv": func(v *view, a action, d details) {
		pageOf(v, a, len(d.Seasons), func(i int) abi.ChatButton {
			s := d.Seasons[i]
			open := a
			open.Kind, open.Season = actSeason, s.Number
			return v.button(seasonLabel(s), open)
		})
	},
	"music": func(v *view, a action, d details) {
		pageOf(v, a, len(d.Albums), func(i int) abi.ChatButton {
			al := d.Albums[i]
			open := a
			open.Kind, open.Album = actAlbum, &al
			return v.button(albumLabel(al), open)
		})
	},
}

// pageOf adds one button per part on the result's current page, then the
// previous/next row.
func pageOf(v *view, a action, n int, button func(i int) abi.ChatButton) {
	pages := pageCount(n, partsPerPage)
	p := min(max(a.Sub, 0), pages-1)
	for i := p * partsPerPage; i < min((p+1)*partsPerPage, n); i++ {
		v.row(button(i))
	}
	v.pager(a, p, pages, func(to *action, n int) { to.Sub = n })
}

func (v *view) overview(s string) {
	if s != "" {
		v.text(long(s))
	}
}

func durationOf(min int) string {
	if min <= 0 {
		return ""
	}
	return duration(min)
}

// count reads "3 seasons", "1 album"; "" for none.
func count(n int, noun string) string {
	switch n {
	case 0:
		return ""
	case 1:
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func seasonLabel(s seasonInfo) string {
	name := "Season " + strconv.Itoa(s.Number)
	if s.Number == 0 {
		name = "Specials"
	}
	year := ""
	if s.AirDate != nil {
		year = strconv.Itoa(s.AirDate.Year())
	}
	return joinFacts(name, count(s.EpisodeCount, "episode"), year)
}

func albumLabel(a albumRef) string {
	label := titled(a.Title, a.Year)
	if a.Type != "" && a.Type != "Album" {
		label = a.Type + " · " + label
	}
	return label
}

// librarySeasons are the seasons "Download all" wants of a series already
// in the library (specials left out); none for anything else.
func librarySeasons(d details) []int {
	if !d.InLibrary {
		return nil
	}
	var out []int
	for _, s := range d.Seasons {
		if s.Number > 0 {
			out = append(out, s.Number)
		}
	}
	return out
}

// ── seasons ──────────────────────────────────────────────────────────────────

// seasonView opens a season: its poster (else the series'), when it aired,
// its episodes and rating, Download, the episode picker and Back.
func (c *conv) seasonView(ctx context.Context, u abi.ChatUpdate, a action) (abi.ChatMessage, error) {
	if a.Pick == nil {
		return c.broken(), nil
	}
	d, err := c.details(ctx, *a.Pick, map[string]any{"season": a.Season})
	if err != nil || d.Season == nil {
		return c.unavailable(ctx, u, a, orMissing(err))
	}
	s := d.Season
	v := c.view(ctx, u, cmp.Or(s.PosterURL, a.Pick.PosterURL), a)
	v.text(bold(a.Pick.name() + " — " + seasonLabel(seasonInfo{Number: s.Number})))
	v.subtitle(seasonYear(s), "Season", count(s.EpisodeCount, "episode"))
	v.fact(seasonRating(s.Rating, c.family))
	v.fact(aired(s))
	v.overview(s.Overview)
	get, pick := a, a
	get.Kind, get.Get = actGet, &download{What: getSeason, Season: s.Number}
	pick.Kind, pick.Eps, pick.Chosen, pick.EpPage = actEpisodes, episodesOf(s), nil, 0
	v.row(v.button(v.mark(marks.ActionDownload)+" Download season", get), v.button("Episodes "+v.mark(marks.NavOpen), pick))
	v.row(v.backButton(a))
	return v.done()
}

func orMissing(err error) error {
	if err == nil {
		return fmt.Errorf("the provider did not describe it")
	}
	return err
}

// aired reads when a season aired: a range, a premiere, or not yet.
func aired(s *seasonDetails) string {
	switch {
	case s.AirFrom != nil && s.AirTo != nil && !s.AirFrom.Equal(*s.AirTo):
		return "Aired " + day(s.AirFrom) + " – " + day(s.AirTo)
	case s.AirFrom != nil:
		return "Aired " + day(s.AirFrom)
	case s.AirDate != nil:
		return "Premiere " + day(s.AirDate)
	}
	return "Not aired yet"
}

// seasonYear is the year a season started airing; 0 when not yet known.
func seasonYear(s *seasonDetails) int {
	if t := cmp.Or(s.AirFrom, s.AirDate); t != nil {
		return t.Year()
	}
	return 0
}

func seasonRating(v float64, f marks.Family) string {
	if v <= 0 {
		return ""
	}
	return ratingText([]rating{{Source: "TMDB", Value: v, Scale: 10}}, f)
}

func episodesOf(s *seasonDetails) []episodeRef {
	out := make([]episodeRef, 0, len(s.Episodes))
	for _, e := range s.Episodes {
		out = append(out, episodeRef{Number: e.Number, Title: e.Title})
	}
	return out
}

// ── the episode picker ──────────────────────────────────────────────────────

// episodesView is the episode picker: a toggle per episode (two per row,
// twenty a page), All, None, paging, Download of the chosen ones and
// Cancel back to the season. Every press edits the same message.
func (c *conv) episodesView(ctx context.Context, u abi.ChatUpdate, a action) (abi.ChatMessage, error) {
	if a.Pick == nil {
		return c.broken(), nil
	}
	v := c.view(ctx, u, a.Shown, a)
	v.text(bold(a.Pick.name() + " — " + seasonLabel(seasonInfo{Number: a.Season})))
	v.text(plain(fmt.Sprintf("Choose episodes: %d of %d chosen.", len(a.Chosen), len(a.Eps))))
	pages := pageCount(len(a.Eps), episodesPerPage)
	p := min(max(a.EpPage, 0), pages-1)
	shown := a.Eps[p*episodesPerPage : min((p+1)*episodesPerPage, len(a.Eps))]
	for i := 0; i < len(shown); i += 2 {
		v.row(v.toggle(a, shown[i]), v.toggleAt(a, shown, i+1))
	}
	at := a
	at.EpPage = p
	v.row(v.button("All", chosen(at, numbers(a.Eps))), v.button("None", chosen(at, nil)))
	v.pager(at, p, pages, func(to *action, n int) { to.EpPage = n })
	v.row(v.confirm(at), v.button("Cancel", a.back()))
	return v.done()
}

// toggle is an episode's ☐/☑ button: pressing it flips the episode.
func (v *view) toggle(a action, e episodeRef) abi.ChatButton {
	mark, next := v.mark(marks.ChoiceOff), append(slices.Clone(a.Chosen), e.Number)
	if slices.Contains(a.Chosen, e.Number) {
		mark, next = v.mark(marks.ChoiceOn), slices.DeleteFunc(slices.Clone(a.Chosen), func(n int) bool { return n == e.Number })
	}
	slices.Sort(next)
	return v.button(fmt.Sprintf("%s %d. %s", mark, e.Number, e.Title), chosen(a, next))
}

func (v *view) toggleAt(a action, eps []episodeRef, i int) abi.ChatButton {
	if i >= len(eps) {
		return abi.ChatButton{}
	}
	return v.toggle(a, eps[i])
}

// confirm downloads the chosen episodes; with none chosen it is left out.
func (v *view) confirm(a action) abi.ChatButton {
	if len(a.Chosen) == 0 {
		return abi.ChatButton{}
	}
	get := a
	get.Kind, get.Get = actGet, &download{What: getEpisodes, Season: a.Season, Episodes: a.Chosen}
	return v.button(fmt.Sprintf("%s Download %d", v.mark(marks.ActionDownload), len(a.Chosen)), get)
}

func chosen(a action, picks []int) action {
	a.Chosen = picks
	return a
}

func numbers(eps []episodeRef) []int {
	out := make([]int, 0, len(eps))
	for _, e := range eps {
		out = append(out, e.Number)
	}
	return out
}

// ── albums ───────────────────────────────────────────────────────────────────

// albumView opens an album: its cover, year, type, genres, rating and
// track count, Download, the page to check it and Back.
func (c *conv) albumView(ctx context.Context, u abi.ChatUpdate, a action) (abi.ChatMessage, error) {
	if a.Pick == nil || a.Album == nil {
		return c.broken(), nil
	}
	args := map[string]any{"albumMbid": a.Album.MBID}
	d, err := c.details(ctx, *a.Pick, args)
	if err != nil || d.Album == nil {
		return c.unavailable(ctx, u, a, orMissing(err))
	}
	al := d.Album
	v := c.view(ctx, u, al.CoverURL, a)
	name := display.Display{Artist: cmp.Or(a.Pick.Artist, a.Pick.Title), Album: cmp.Or(al.Title, a.Album.Title)}
	v.text(bold(v.mark(marks.KindMusic) + " " + name.String()))
	v.subtitle(cmp.Or(al.Year, a.Album.Year), cmp.Or(al.Type, a.Album.Type), count(al.TrackCount, "track"))
	v.fact(ratingText(al.Ratings, c.family))
	v.fact(joinFacts(al.Genres...))
	get := a
	get.Kind, get.Get = actGet, &download{What: getAlbum, Album: a.Album}
	v.row(v.button(v.mark(marks.ActionDownload)+" Download album", get), v.outside(al.Link))
	v.row(v.backButton(a))
	return v.done()
}

func yearOf(y int) string {
	if y <= 0 {
		return ""
	}
	return strconv.Itoa(y)
}
