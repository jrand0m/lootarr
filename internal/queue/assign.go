// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package queue

import (
	"context"
	"errors"
	"fmt"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/parse"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
)

// Shelf finds the library items a download can be for.
type Shelf interface {
	// Candidates are the library items of a kind for a release: the ones its
	// name names when query is empty, else the ones whose title holds the
	// query; each with the links the release would make to it.
	Candidates(ctx context.Context, kind domain.MediaKind, release, query string) ([]Candidate, error)
	// Check fails unless every ref is a library item of the kind that a
	// download links to: a movie, an episode or an album.
	Check(ctx context.Context, kind domain.MediaKind, refs []domain.ItemRef) error
}

// Unit is one episode of a series candidate.
type Unit struct {
	Item     domain.ItemRef `json:"item"`
	Season   int            `json:"season"`
	Number   int            `json:"number"`
	Label    string         `json:"label"`
	Proposed bool           `json:"proposed"` // the release name covers it
}

// Candidate is a library item a download can be assigned to.
type Candidate struct {
	Item     domain.ItemRef   `json:"item"`
	Title    string           `json:"title"`
	Year     int              `json:"year,omitempty"`
	Subtitle string           `json:"subtitle,omitempty"` // the artist of an album
	Exact    bool             `json:"exact"`              // the release name names it
	Links    []domain.ItemRef `json:"links"`              // what the download is linked to when it is picked
	Units    []Unit           `json:"units,omitempty"`    // a series' episodes
}

// Parsed is what a release name says about what it is.
type Parsed struct {
	Title    string `json:"title"`
	Year     int    `json:"year,omitempty"`
	Seasons  []int  `json:"seasons,omitempty"`
	Episodes []int  `json:"episodes,omitempty"`
	Artist   string `json:"artist,omitempty"`
	Album    string `json:"album,omitempty"`
}

// KindChoice is a media kind a download can be assigned to, with the
// category its client files that kind under.
type KindChoice struct {
	Kind        domain.MediaKind `json:"kind"`
	Category    string           `json:"category"`
	Mode        domain.KindMode  `json:"mode"`
	Unavailable string           `json:"unavailable,omitempty"`
}

// AssignOptions is everything the owner needs to assign one download.
type AssignOptions struct {
	Download   int64            `json:"download"`
	Title      string           `json:"title"`
	Downloader domain.ObjectKey `json:"downloader"`
	Category   string           `json:"category"`
	Attention  *Attention       `json:"attention,omitempty"`
	Kind       domain.MediaKind `json:"kind"`
	Kinds      []KindChoice     `json:"kinds"`
	Parsed     Parsed           `json:"parsed"`
	Candidates []Candidate      `json:"candidates"`
}

// AssignTarget is one download to assign, with the items picked for it
// (none: the release name decides; Unlinked: link nothing, only re-file).
type AssignTarget struct {
	ID       int64            `json:"id"`
	Items    []domain.ItemRef `json:"items,omitempty"`
	Unlinked bool             `json:"unlinked,omitempty"`
}

// AssignRequest assigns downloads to one kind.
type AssignRequest struct {
	Kind    domain.MediaKind `json:"kind"`
	Targets []AssignTarget   `json:"targets"`
	Confirm bool             `json:"confirm,omitempty"` // link items the release name does not name
	DryRun  bool             `json:"dryRun,omitempty"`  // say what would happen, change nothing
}

// Outcomes of one assignment.
const (
	Assigned          = "assigned"
	Planned           = "planned"
	NeedsConfirmation = "needs-confirmation"
	AssignFailed      = "failed"
)

// AssignResult is what happened to one download.
type AssignResult struct {
	ID         int64            `json:"id"`
	Status     string           `json:"status"`
	Category   string           `json:"category,omitempty"`
	Links      []domain.ItemRef `json:"links"`
	Imported   bool             `json:"imported,omitempty"`
	Message    string           `json:"message"`
	Candidates []Candidate      `json:"candidates,omitempty"`
}

// MaxAssign caps the downloads in one request.
const MaxAssign = 100

// ErrNotAssignable: the download is importing, imported or removed.
var ErrNotAssignable = errors.New("only a download that is not importing, imported or removed can be assigned")

// assignKinds are offered in this order.
var assignKinds = []domain.MediaKind{domain.KindMovie, domain.KindTV, domain.KindMusic, domain.KindBook}

// unavailable kinds cannot be imported yet.
var unavailable = map[domain.MediaKind]string{domain.KindBook: "Books cannot be imported yet"}

// assignable are the states a download can be assigned in.
var assignable = map[domain.DownloadState]bool{
	domain.StateQueued: true, domain.StateDownloading: true, domain.StateStalled: true, domain.StateCompleted: true,
	domain.StateImportPending: true, domain.StateImportBlocked: true, domain.StateFailed: true,
}

// parsedOf reads what a release name says, as a kind reads it.
func parsedOf(title string, kind domain.MediaKind) Parsed {
	if kind == domain.KindMusic {
		m := parse.ParseMusic(title)
		return Parsed{Artist: m.Artist, Album: m.Album, Year: m.Year.Value}
	}
	p := parse.ParseRelease(title)
	return Parsed{Title: p.Title, Year: p.Year.Value, Seasons: p.Episode.Seasons, Episodes: p.Episode.Episodes}
}

// guessKind is the kind a download most likely is: the kind of its links,
// else TV when its name addresses episodes, music when it names an audio
// format, else its own kind, else movie.
func guessKind(d store.StoredDownload) domain.MediaKind {
	if len(d.Links) > 0 {
		return d.Links[0].Item.Kind
	}
	if parse.ParseRelease(d.Title).Episode.Kind != parse.EpisodeNone {
		return domain.KindTV
	}
	if m := parse.ParseMusic(d.Title); m.Format.Known && m.Artist != "" {
		return domain.KindMusic
	}
	if d.Kind != "" {
		return d.Kind
	}
	return domain.KindMovie
}

// verdict is whether a target can be linked as asked.
type verdict struct {
	links      []domain.ItemRef
	ok         bool
	message    string
	candidates []Candidate
}

// resolveTarget decides what a target is linked to (pure). Items picked by
// hand are linked when the release name names each of them, or when the
// owner confirmed. Without items, the one candidate the name names is
// linked; several, or one whose episodes the name does not cover, need the
// owner; none leaves the download unlinked.
func resolveTarget(items []domain.ItemRef, cands []Candidate, confirm bool) verdict {
	exact := exactOnes(cands)
	if len(items) > 0 {
		if confirm || named(items, exact) {
			return verdict{links: items, ok: true}
		}
		return verdict{message: "The release name does not name everything you picked; confirm to link it anyway", candidates: exact}
	}
	switch {
	case len(exact) > 1:
		return verdict{message: fmt.Sprintf("%d library items match the release name; pick one", len(exact)), candidates: exact}
	case len(exact) == 1 && len(exact[0].Links) == 0:
		return verdict{message: exact[0].Title + " matches, but the release name covers none of its episodes; pick them", candidates: exact}
	case len(exact) == 1:
		return verdict{links: exact[0].Links, ok: true}
	}
	return verdict{links: []domain.ItemRef{}, ok: true}
}

func exactOnes(cands []Candidate) []Candidate {
	var out []Candidate
	for _, c := range cands {
		if c.Exact {
			out = append(out, c)
		}
	}
	return out
}

// named reports whether every item is one the exact candidates link to.
func named(items []domain.ItemRef, exact []Candidate) bool {
	ok := map[refKey]bool{}
	for _, c := range exact {
		for _, l := range c.Links {
			ok[keyOf(l)] = true
		}
	}
	for _, it := range items {
		if !ok[keyOf(it)] {
			return false
		}
	}
	return true
}

// refKey compares item refs without their variant.
type refKey struct {
	kind domain.MediaKind
	id   int64
}

func keyOf(r domain.ItemRef) refKey { return refKey{r.Kind, r.ID} }

// summary is the one-line outcome for the owner.
func summary(category string, links int, imported, dryRun bool) string {
	verb, link := "Filed under “"+category+"”", " and linked to "
	if dryRun {
		verb, link = "Would file under “"+category+"”", " and link to "
	}
	if links == 0 {
		return verb + "; no library item picked, so it stays unlinked"
	}
	msg := verb + link + plural(links, "item")
	if imported {
		msg += "; import started"
	}
	return msg
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// AssignOptions reads what the owner chooses from to assign a download:
// the kinds with their categories, what the release name says, and library
// candidates for kind (the likely kind when empty) and query. It changes
// nothing.
func (s *Service) AssignOptions(ctx context.Context, id int64, kind domain.MediaKind, query string) (AssignOptions, error) {
	d, err := s.load(ctx, id)
	if err != nil {
		return AssignOptions{}, err
	}
	return s.optionsFor(ctx, d, Triage(d, s.ownCategory(d), s.d.Modes.Of(d.Kind)), kind, query)
}

// optionsFor are the assign options of d, stored or not.
func (s *Service) optionsFor(ctx context.Context, d store.StoredDownload, a *Attention, kind domain.MediaKind, query string) (AssignOptions, error) {
	if kind == "" {
		kind = guessKind(d)
	}
	cands, err := s.candidates(ctx, kind, d.Title, query)
	if err != nil {
		return AssignOptions{}, err
	}
	return AssignOptions{Download: d.ID, Title: d.Title, Downloader: d.Downloader, Category: d.Category,
		Attention: a, Kind: kind, Kinds: s.kindChoices(d), Parsed: parsedOf(d.Title, kind), Candidates: cands}, nil
}

func (s *Service) candidates(ctx context.Context, kind domain.MediaKind, release, query string) ([]Candidate, error) {
	if s.d.Shelf == nil {
		return []Candidate{}, nil
	}
	return s.d.Shelf.Candidates(ctx, kind, release, query)
}

// kindChoices are the kinds with the category d's client files them under.
func (s *Service) kindChoices(d store.StoredDownload) []KindChoice {
	dl, _ := s.downloader(d.Downloader)
	out := make([]KindChoice, len(assignKinds))
	for i, k := range assignKinds {
		out[i] = KindChoice{Kind: k, Category: categoryOr(dl, k), Mode: s.d.Modes.Of(k), Unavailable: unavailable[k]}
	}
	return out
}

// categoryOr is the client's category for kind, the default without a client.
func categoryOr(dl plugin.Downloader, kind domain.MediaKind) string {
	if dl == nil {
		return DefaultCategories[kind]
	}
	return CategoryFor(dl, kind)
}

// Assign files downloads under a kind's category in their clients and links
// them to library items, then hands finished ones to the import. Each
// download has its own result; a dry run only reports what would happen.
func (s *Service) Assign(ctx context.Context, req AssignRequest) ([]AssignResult, error) {
	if _, err := domain.ParseMediaKind(string(req.Kind)); err != nil {
		return nil, plugin.Errorf(plugin.ClassConfig, "%v", err)
	}
	if len(req.Targets) == 0 || len(req.Targets) > MaxAssign {
		return nil, plugin.Errorf(plugin.ClassConfig, "assign 1 to %d downloads at a time", MaxAssign)
	}
	out := make([]AssignResult, len(req.Targets))
	for i, t := range req.Targets {
		out[i] = s.assignOne(ctx, req, t)
	}
	return out, nil
}

func (s *Service) assignOne(ctx context.Context, req AssignRequest, t AssignTarget) AssignResult {
	d, v, err := s.plan(ctx, req, t)
	switch {
	case err != nil:
		return AssignResult{ID: t.ID, Status: AssignFailed, Links: []domain.ItemRef{}, Message: err.Error()}
	case !v.ok:
		return AssignResult{ID: t.ID, Status: NeedsConfirmation, Links: []domain.ItemRef{}, Message: v.message, Candidates: v.candidates}
	case req.DryRun:
		cat := s.targetCategory(d, req.Kind)
		return AssignResult{ID: t.ID, Status: Planned, Category: cat, Links: v.links, Message: summary(cat, len(v.links), false, true)}
	}
	return s.applyAssign(ctx, d, req.Kind, v.links)
}

// plan checks that a target can be assigned and decides its links; it
// changes nothing.
func (s *Service) plan(ctx context.Context, req AssignRequest, t AssignTarget) (store.StoredDownload, verdict, error) {
	d, err := s.load(ctx, t.ID)
	if err != nil {
		return d, verdict{}, err
	}
	if err := s.canAssign(d, req.Kind); err != nil {
		return d, verdict{}, err
	}
	if err := s.checkPick(ctx, req.Kind, t.Items, req.DryRun); err != nil {
		return d, verdict{}, err
	}
	if t.Unlinked && len(t.Items) == 0 {
		return d, verdict{links: []domain.ItemRef{}, ok: true}, nil
	}
	cands, err := s.candidates(ctx, req.Kind, d.Title, "")
	if err != nil {
		return d, verdict{}, err
	}
	return d, resolveTarget(t.Items, cands, req.Confirm), nil
}

// checkPick refuses a dry run into a kind that is not active, and picked
// items that are not in the library.
func (s *Service) checkPick(ctx context.Context, kind domain.MediaKind, items []domain.ItemRef, dryRun bool) error {
	if dryRun {
		if err := s.d.Modes.CheckActive(kind); err != nil {
			return err
		}
	}
	if len(items) > 0 && s.d.Shelf != nil {
		return s.d.Shelf.Check(ctx, kind, items)
	}
	return nil
}

// canAssign refuses a download in the wrong state or without its client,
// and a kind that cannot be imported. A kind that is not active is refused
// by the dry run, and recorded as a shadow write by the real run.
func (s *Service) canAssign(d store.StoredDownload, kind domain.MediaKind) error {
	if !assignable[d.State] {
		return fmt.Errorf("%w (download %d is %s)", ErrNotAssignable, d.ID, d.State)
	}
	if err := importableKind(kind); err != nil {
		return err
	}
	if _, ok := s.downloader(d.Downloader); !ok {
		return ErrNoDownloader
	}
	return nil
}

// targetCategory is where an assigned download is filed: the kind's
// category in its client; a download parked in the hold category stays
// there.
func (s *Service) targetCategory(d store.StoredDownload, kind domain.MediaKind) string {
	if d.Category == domain.HoldCategory {
		return domain.HoldCategory
	}
	dl, _ := s.downloader(d.Downloader)
	return categoryOr(dl, kind)
}

// applyAssign re-files and re-links one download and hands it to the import when
// it is finished.
func (s *Service) applyAssign(ctx context.Context, d store.StoredDownload, kind domain.MediaKind, refs []domain.ItemRef) AssignResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	cat := s.targetCategory(d, kind)
	fail := func(err error) AssignResult {
		return AssignResult{ID: d.ID, Status: AssignFailed, Links: []domain.ItemRef{}, Message: err.Error()}
	}
	if err := s.refile(ctx, d, kind, cat); err != nil {
		return fail(err)
	}
	if err := s.d.Repo.Reassign(ctx, d.ID, kind, cat, pending(refs)); err != nil {
		return fail(err)
	}
	after, err := s.load(ctx, d.ID)
	if err != nil {
		return fail(err)
	}
	imported := len(refs) > 0 && s.retry(ctx, after) == nil
	s.publish(domain.EvDownloadAssigned, "user", s.d.ItemTitles(ctx, refs), domain.DownloadAssignedData{DownloadID: d.ID, Title: d.Title,
		Downloader: d.Downloader, FromKind: d.Kind, ToKind: kind, FromCategory: d.Category, ToCategory: cat, Links: refs, Imported: imported})
	s.d.Log.Info("download assigned", "download", d.ID, "kind", kind, "category", cat, "links", len(refs), "imported", imported)
	s.Wake()
	return AssignResult{ID: d.ID, Status: Assigned, Category: cat, Links: refs, Imported: imported, Message: summary(cat, len(refs), imported, false)}
}

// refile moves the download to cat in its client when it is elsewhere; the
// kind's mode decides whether the write is sent.
func (s *Service) refile(ctx context.Context, d store.StoredDownload, kind domain.MediaKind, cat string) error {
	as := d
	as.Kind = kind
	if err := s.guard(ctx, as, "category", map[string]any{"category": cat}); err != nil {
		return err
	}
	if d.Category == cat {
		return nil
	}
	dl, _ := s.downloader(d.Downloader)
	c, ok := plugin.As[plugin.Categoriser](dl)
	if !ok {
		return unsupported("category")
	}
	s.ensureCategory(ctx, Downloader{Key: d.Downloader, Impl: dl}, cat)
	return c.SetCategory(ctx, d.DownloadID, cat)
}

func pending(refs []domain.ItemRef) []domain.DownloadLink {
	out := make([]domain.DownloadLink, len(refs))
	for i, r := range refs {
		out[i] = domain.DownloadLink{Item: r, Status: domain.LinkPending}
	}
	return out
}
