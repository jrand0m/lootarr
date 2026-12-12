// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package mcp

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/keeper"
	"github.com/jrand0m/lootarr/internal/lifecycle"
	"github.com/jrand0m/lootarr/internal/queue"
	"github.com/jrand0m/lootarr/internal/store"
)

// Torrents is the torrent keeper: the archive of every torrent the clients
// listed, the one-time cleanup and the re-download offers (keeper.Service).
type Torrents interface {
	Archive(ctx context.Context, f store.TorrentFilter, cursor string, limit int) ([]store.TorrentRecord, string, error)
	Torrent(ctx context.Context, id int64) (store.TorrentRecord, error)
	TorrentOfDownload(ctx context.Context, downloadID int64) (store.TorrentRecord, error)
	Cleanup(ctx context.Context, client domain.ObjectKey, check bool) (keeper.CleanupView, error)
	ConfirmCleanup(ctx context.Context, client domain.ObjectKey, group lifecycle.GroupKey, expect int, only []int64) (keeper.CleanupResult, error)
	Redownload(ctx context.Context, torrentID int64) (keeper.Readd, error)
	Offers(ctx context.Context, state string) ([]keeper.OfferView, error)
	AnswerOffer(ctx context.Context, id int64, accept bool) (keeper.OfferView, *keeper.Readd, error)
}

// TorrentOut is an archived torrent as the lists show it, without its magnet.
type TorrentOut struct {
	ID          int64                 `json:"id"`
	Client      string                `json:"client"`
	InfoHash    string                `json:"infoHash"`
	Name        string                `json:"name"`
	Size        int64                 `json:"size"`
	Category    string                `json:"category"`
	Private     bool                  `json:"private"`
	Trackers    []string              `json:"trackers"`
	Phase       lifecycle.Phase       `json:"phase"`
	CompletedOn *time.Time            `json:"completedOn,omitempty"`
	Grabbed     bool                  `json:"grabbed"`
	DownloadID  int64                 `json:"downloadId,omitempty"`
	FirstSeen   time.Time             `json:"firstSeen"`
	LastSeen    time.Time             `json:"lastSeen"`
	InClient    bool                  `json:"inClient"`
	Metadata    store.MetadataState   `json:"metadata"`
	Verdict     lifecycle.Verdict     `json:"verdict"`
	Removal     *store.TorrentRemoval `json:"removal,omitempty"`
}

func torrentOut(r store.TorrentRecord) TorrentOut {
	return TorrentOut{ID: r.ID, Client: r.Client, InfoHash: r.InfoHash, Name: r.Name, Size: r.Size, Category: r.Category,
		Private: r.Private, Trackers: orEmpty(r.Trackers), Phase: r.Phase, CompletedOn: r.CompletedOn, Grabbed: r.DownloadID != 0,
		DownloadID: r.DownloadID, FirstSeen: r.FirstSeen, LastSeen: r.LastSeen, InClient: r.InClient, Metadata: r.Metadata,
		Verdict: r.Verdict, Removal: r.Removal}
}

// TorrentDetailOut is get_torrent: the record with its files, its magnet
// (empty for a private torrent, with a note) and the download that grabbed it.
type TorrentDetailOut struct {
	TorrentOut
	Magnet   string              `json:"magnet"`
	Files    []lifecycle.File    `json:"files"`
	Download *TorrentDownloadOut `json:"download,omitempty"`
	Note     string              `json:"note,omitempty"`
}

// TorrentDownloadOut is the download that grabbed a torrent.
type TorrentDownloadOut struct {
	ID    int64                `json:"id"`
	State domain.DownloadState `json:"state"`
}

// privateNote stands in for a private torrent's magnet.
const privateNote = "private torrent: copy its magnet in the web UI"

// CleanupOut is torrent_cleanup: a client's cleanup groups, each with one
// page of its members and how many follow.
type CleanupOut struct {
	Client    string                 `json:"client"`
	CheckedAt time.Time              `json:"checkedAt"`
	Checking  int                    `json:"checking"`
	Groups    []CleanupGroupOut      `json:"groups"`
	Excluded  keeper.CleanupExcluded `json:"excluded"`
}

// CleanupGroupOut is one cleanup group.
type CleanupGroupOut struct {
	Key           lifecycle.GroupKey `json:"key"`
	Count         int                `json:"count"`
	Size          int64              `json:"size"`
	Removable     int                `json:"removable"`
	RemovableSize int64              `json:"removableSize"`
	Kept          int                `json:"kept"`
	Members       []CleanupMemberOut `json:"members"`
	More          int                `json:"more"` // members after this page
}

// CleanupMemberOut is one torrent of a cleanup group.
type CleanupMemberOut struct {
	TorrentID int64             `json:"torrentId"`
	Name      string            `json:"name"`
	Size      int64             `json:"size"`
	Phase     lifecycle.Phase   `json:"phase"`
	Verdict   lifecycle.Verdict `json:"verdict"`
	Removable bool              `json:"removable"`
	Why       string            `json:"why"`
	Delete    int               `json:"delete"`
	Keep      int               `json:"keep"`
	Waiting   bool              `json:"waiting,omitempty"`
}

// ConfirmCleanupOut is confirm_torrent_cleanup: the totals and the first
// results, with how many more there are.
type ConfirmCleanupOut struct {
	Results []keeper.CleanupOutcome `json:"results"`
	More    int                     `json:"more"`
	Removed int                     `json:"removed"`
	Kept    int                     `json:"kept"`
	Failed  int                     `json:"failed"`
}

// OffersOut is list_redownload_offers.
type OffersOut struct {
	Offers []keeper.OfferView `json:"offers"`
}

// OfferAnswerOut is answer_redownload_offer: the offer's new state and the
// download an accepted offer started.
type OfferAnswerOut struct {
	State      string `json:"state"`
	DownloadID int64  `json:"downloadId,omitempty"`
}

// cleanupPage is how many members of a group, and results of a
// confirmation, one answer shows.
const cleanupPage = 10

// cleanupGroups are the cleanup's groups in the order it lists them.
var cleanupGroups = []string{string(lifecycle.GroupImportedStopped), string(lifecycle.GroupGivenUp),
	string(lifecycle.GroupStuckUntracked), string(lifecycle.GroupFinishedUntracked)}

// offerStates are the states the offer list filters by.
var offerStates = []string{keeper.OfferOpen, keeper.OfferAccepted, keeper.OfferDismissed, keeper.OfferSuperseded, "all"}

type archiveIn struct {
	paging
	Client   string `json:"client"`
	Grabbed  *bool  `json:"grabbed"`
	InClient *bool  `json:"inClient"`
	Query    string `json:"query"`
}

type getTorrentIn struct {
	ID         int64 `json:"id"`
	DownloadID int64 `json:"downloadId"`
}

type cleanupIn struct {
	Client string `json:"client"`
	Group  string `json:"group"`
	Page   int    `json:"page"`
}

type confirmCleanupIn struct {
	Client string `json:"client"`
	Group  string `json:"group"`
	Expect int    `json:"expect"`
}

type redownloadIn struct {
	TorrentID int64 `json:"torrentId"`
}

type offersIn struct {
	State string `json:"state"`
}

type answerOfferIn struct {
	OfferID int64  `json:"offerId"`
	Answer  string `json:"answer"`
}

func (s *Service) torrentTools() []Tool {
	client := str("The download client's key, as list_downloaders shows it.")
	group := enum("The cleanup group.", cleanupGroups...)
	return wiredTools(s.d.Torrents != nil,
		Tool{Name: "list_torrent_archive", Title: "List archived torrents",
			Description: "Every torrent the download clients listed, kept after it leaves its client: name, size, category, tracker " +
				"addresses, state, whether lootarr grabbed it and its download, whether the client still lists it, whether its " +
				".torrent file is stored, whether the library holds its files, and how it was removed. Last seen first; filter by " +
				"client, grabbed, inClient or text in the name. Magnet links are not listed: get_torrent shows one.",
			Input: object(withPaging(map[string]schema{"client": client,
				"grabbed":  boolean("Only torrents lootarr grabbed (true) or did not grab (false)."),
				"inClient": boolean("Only torrents the client still lists (true) or no longer lists (false)."),
				"query":    str("Only torrents whose name contains this text.")})),
			Output: outputOf[page[TorrentOut]](), Run: bind(s.listTorrentArchive)},
		Tool{Name: "get_torrent", Title: "Get an archived torrent",
			Description: "One archived torrent, by its id or by the download that grabbed it: what list_torrent_archive shows, its " +
				"files and its magnet link. A private torrent's magnet is not shown: it can be copied in the web UI.",
			Input: object(map[string]schema{"id": integer("The torrent's id."),
				"downloadId": integer("The id of the download that grabbed the torrent.")}),
			Output: outputOf[TorrentDetailOut](), Run: bind(s.getTorrent)},
		Tool{Name: "torrent_cleanup", Title: "Torrent cleanup groups",
			Description: "Groups of torrents in a download client that can leave it: imported and stopped, given up, stuck and not " +
				"grabbed by lootarr, finished and not grabbed by lootarr, with counts, sizes and which ones are kept and why. Each " +
				"group shows 10 torrents, largest first, and how many more there are; group and page show the others. Without " +
				"client, the only torrent client is used. Reads only.",
			Input: object(map[string]schema{"client": client, "group": enum("Only this group.", cleanupGroups...),
				"page": integer("1-based page of each group's torrents (10 per page).")}),
			Output: outputOf[CleanupOut](), Run: bind(s.torrentCleanup)},
		Tool{Name: "confirm_torrent_cleanup", Title: "Remove a cleanup group", Write: true, Destructive: true,
			Description: "Remove the removable torrents of one cleanup group from their client. expect is the removable count " +
				"torrent_cleanup showed; when the group changed since, nothing is removed and the error conflict names the new " +
				"count. Library files always stay, a torrent's own files are deleted only where the library holds a copy of its " +
				"own, and magnets and .torrent files are kept. Answers how many were removed, kept and failed, with the first 10 results.",
			Input: object(map[string]schema{"client": client, "group": group,
				"expect": integer("The removable count torrent_cleanup showed for the group.")}, "client", "group", "expect"),
			Output: outputOf[ConfirmCleanupOut](), Run: bind(s.confirmTorrentCleanup)},
		Tool{Name: "redownload_release", Title: "Download an archived torrent again", Write: true,
			Description: "Add an archived torrent to its client again, from its stored .torrent file or else its magnet. A torrent " +
				"lootarr grabbed starts a new download for the same items; one lootarr did not grab goes back to its category. " +
				"Errors: conflict (the client already holds it), no_magnet.",
			Input:  object(map[string]schema{"torrentId": integer("The archived torrent's id.")}, "torrentId"),
			Output: outputOf[keeper.Readd](), Run: bind(s.redownloadRelease)},
		Tool{Name: "list_redownload_offers", Title: "List re-download offers",
			Description: "Offers to download a torrent again because a library file it gave went missing: the torrent, the item, " +
				"the missing path and the offer's state. Open offers unless state says otherwise.",
			Input:  object(map[string]schema{"state": enum("The offers' state (default open).", offerStates...)}),
			Output: outputOf[OffersOut](), Run: bind(s.listRedownloadOffers)},
		Tool{Name: "answer_redownload_offer", Title: "Answer a re-download offer", Write: true,
			Description: "Answer a re-download offer: accept adds the torrent to its client again and starts its download; dismiss " +
				"closes the offer. Errors: conflict (already answered).",
			Input: object(map[string]schema{"offerId": integer("The offer's id."),
				"answer": enum("The answer.", "accept", "dismiss")}, "offerId", "answer"),
			Output: outputOf[OfferAnswerOut](), Run: bind(s.answerRedownloadOffer)},
	)
}

func (s *Service) listTorrentArchive(ctx context.Context, in archiveIn) (Result, error) {
	f := store.TorrentFilter{Client: in.Client, Grabbed: in.Grabbed, InClient: in.InClient, Query: in.Query}
	recs, next, err := s.d.Torrents.Archive(ctx, f, in.Cursor, in.size())
	if err != nil {
		return Result{}, torrentErr(err)
	}
	p := page[TorrentOut]{Items: make([]TorrentOut, len(recs)), NextCursor: next}
	for i, r := range recs {
		p.Items[i] = torrentOut(r)
	}
	return Result{Text: countText(len(recs), "torrents", next), Data: p}, nil
}

func (s *Service) getTorrent(ctx context.Context, in getTorrentIn) (Result, error) {
	rec, err := s.findTorrent(ctx, in)
	if err != nil {
		return Result{}, err
	}
	out := TorrentDetailOut{TorrentOut: torrentOut(rec), Magnet: rec.Magnet, Files: orEmpty(rec.Files), Download: s.downloadOf(ctx, rec.DownloadID)}
	text := rec.Name
	if rec.Private {
		out.Magnet, out.Note = "", privateNote
		text += " (" + privateNote + ")"
	}
	return Result{Text: text, Data: out}, nil
}

// findTorrent looks a record up by its id or by its download's.
func (s *Service) findTorrent(ctx context.Context, in getTorrentIn) (store.TorrentRecord, error) {
	var (
		rec store.TorrentRecord
		err error
	)
	switch {
	case (in.ID == 0) == (in.DownloadID == 0):
		return rec, torrentArg("id", "give either id or downloadId")
	case in.ID != 0:
		rec, err = s.d.Torrents.Torrent(ctx, in.ID)
	default:
		rec, err = s.d.Torrents.TorrentOfDownload(ctx, in.DownloadID)
	}
	return rec, torrentErr(err)
}

// downloadOf is the download that grabbed a torrent, nil when the queue does
// not know it (or the torrent was not grabbed).
func (s *Service) downloadOf(ctx context.Context, id int64) *TorrentDownloadOut {
	if s.d.Downloaders == nil {
		return nil
	}
	d, err := s.d.Downloaders.Detail(ctx, id)
	if err != nil {
		return nil
	}
	return &TorrentDownloadOut{ID: d.ID, State: d.State}
}

func (s *Service) torrentCleanup(ctx context.Context, in cleanupIn) (Result, error) {
	if in.Group != "" && !slices.Contains(cleanupGroups, in.Group) {
		return Result{}, torrentArg("group", "one of "+strings.Join(cleanupGroups, ", "))
	}
	client, err := s.cleanupClient(ctx, in.Client)
	if err != nil {
		return Result{}, err
	}
	v, err := s.d.Torrents.Cleanup(ctx, client, false)
	if err != nil {
		return Result{}, torrentErr(err)
	}
	out := CleanupOut{Client: v.Client, CheckedAt: v.CheckedAt, Checking: v.Checking, Excluded: v.Excluded,
		Groups: groupsOut(v.Groups, lifecycle.GroupKey(in.Group), max(in.Page, 1))}
	return Result{Text: cleanupText(v), Data: out}, nil
}

// cleanupText sums a cleanup up in one line.
func cleanupText(v keeper.CleanupView) string {
	count, removable := 0, 0
	for _, g := range v.Groups {
		count += g.Count
		removable += g.Removable
	}
	return fmt.Sprintf("%s: %d torrents in the cleanup groups, %d can go, %d checking", v.Client, count, removable, v.Checking)
}

// groupsOut pages the members of the groups (only the one named, when one
// is).
func groupsOut(groups []lifecycle.Group, only lifecycle.GroupKey, page int) []CleanupGroupOut {
	out := []CleanupGroupOut{}
	for _, g := range groups {
		if only != "" && g.Key != only {
			continue
		}
		members, more := window(g.Members, (page-1)*cleanupPage, cleanupPage)
		o := CleanupGroupOut{Key: g.Key, Count: g.Count, Size: g.Size, Removable: g.Removable, RemovableSize: g.RemovableSize,
			Kept: g.Kept, Members: make([]CleanupMemberOut, len(members)), More: more}
		for i, m := range members {
			o.Members[i] = CleanupMemberOut(m)
		}
		out = append(out, o)
	}
	return out
}

// window is n items of all from an offset on, and how many follow them.
func window[T any](all []T, from, n int) ([]T, int) {
	from = min(from, len(all))
	to := min(from+n, len(all))
	return append([]T{}, all[from:to]...), len(all) - to
}

// cleanupClient is the client named, else the only torrent client.
func (s *Service) cleanupClient(ctx context.Context, named string) (domain.ObjectKey, error) {
	if named != "" {
		return domain.ObjectKey(named), nil
	}
	if s.d.Downloaders == nil {
		return "", torrentArg("client", "name the download client")
	}
	return onlyTorrentClient(s.d.Downloaders.Clients(ctx))
}

// onlyTorrentClient is the one client that takes torrents.
func onlyTorrentClient(views []queue.ClientView) (domain.ObjectKey, error) {
	var keys []string
	for _, v := range views {
		if slices.Contains(v.Protocols, domain.ProtoTorrent) {
			keys = append(keys, string(v.Key))
		}
	}
	switch len(keys) {
	case 0:
		return "", TorrentError{Code: "unavailable", Msg: "no torrent client is set up"}
	case 1:
		return domain.ObjectKey(keys[0]), nil
	}
	return "", torrentArg("client", "name one of "+strings.Join(keys, ", "))
}

func (s *Service) confirmTorrentCleanup(ctx context.Context, in confirmCleanupIn) (Result, error) {
	if in.Client == "" {
		return Result{}, torrentArg("client", "name the download client")
	}
	res, err := s.d.Torrents.ConfirmCleanup(ctx, domain.ObjectKey(in.Client), lifecycle.GroupKey(in.Group), in.Expect, nil)
	if err != nil {
		return Result{}, torrentErr(err)
	}
	first, more := window(res.Results, 0, cleanupPage)
	out := ConfirmCleanupOut{Results: first, More: more, Removed: res.Removed, Kept: res.Kept, Failed: res.Failed}
	return Result{Text: fmt.Sprintf("removed %d · kept %d · failed %d", res.Removed, res.Kept, res.Failed), Data: out}, nil
}

func (s *Service) redownloadRelease(ctx context.Context, in redownloadIn) (Result, error) {
	r, err := s.d.Torrents.Redownload(ctx, in.TorrentID)
	if err != nil {
		return Result{}, torrentErr(err)
	}
	return Result{Text: readdText(r.DownloadID), Data: r}, nil
}

// readdText says what adding a torrent again started.
func readdText(downloadID int64) string {
	if downloadID == 0 {
		return "added to its client again"
	}
	return fmt.Sprintf("downloading again as download %d", downloadID)
}

func (s *Service) listRedownloadOffers(ctx context.Context, in offersIn) (Result, error) {
	state := in.State
	if state == "" {
		state = keeper.OfferOpen
	}
	if !slices.Contains(offerStates, state) {
		return Result{}, torrentArg("state", "one of "+strings.Join(offerStates, ", "))
	}
	offers, err := s.d.Torrents.Offers(ctx, state)
	if err != nil {
		return Result{}, torrentErr(err)
	}
	return Result{Text: countText(len(offers), "offers", ""), Data: OffersOut{Offers: orEmpty(offers)}}, nil
}

func (s *Service) answerRedownloadOffer(ctx context.Context, in answerOfferIn) (Result, error) {
	if in.Answer != "accept" && in.Answer != "dismiss" {
		return Result{}, torrentArg("answer", "accept or dismiss")
	}
	v, readd, err := s.d.Torrents.AnswerOffer(ctx, in.OfferID, in.Answer == "accept")
	if err != nil {
		return Result{}, torrentErr(err)
	}
	out := OfferAnswerOut{State: v.State}
	if readd != nil {
		out.DownloadID = readd.DownloadID
	}
	return Result{Text: v.State + ": " + readdText(out.DownloadID), Data: out}, nil
}

// orEmpty lists none instead of null.
func orEmpty[T any](list []T) []T {
	if list == nil {
		return []T{}
	}
	return list
}

// TorrentError is a refusal of a torrent tool with a code a client can act
// on: not_found, conflict (a cleanup group that changed reads
// "conflict: cleanup_changed <removable now>: …"), invalid_argument,
// no_magnet, unavailable.
type TorrentError struct{ Code, Msg string }

func (e TorrentError) Error() string { return e.Code + ": " + e.Msg }

func torrentArg(field, msg string) error {
	return TorrentError{Code: "invalid_argument", Msg: field + ": " + msg}
}

// torrentCodes are the keeper's refusals and their codes.
var torrentCodes = []struct {
	err  error
	code string
}{
	{keeper.ErrNotFound, "not_found"}, {keeper.ErrConflict, "conflict"}, {keeper.ErrOfferClosed, "conflict"},
	{keeper.ErrUnknownGroup, "invalid_argument"}, {keeper.ErrNoMagnet, "no_magnet"}, {keeper.ErrUnavailable, "unavailable"},
	{queue.ErrNoDownloader, "unavailable"}, {store.ErrBadCursor, "invalid_argument"},
}

// torrentErr codes the keeper's refusals; other errors pass through.
func torrentErr(err error) error {
	var changed keeper.CleanupChanged
	if errors.As(err, &changed) {
		return TorrentError{Code: "conflict", Msg: fmt.Sprintf("cleanup_changed %d: %s", changed.Removable, changed.Error())}
	}
	for _, c := range torrentCodes {
		if errors.Is(err, c.err) {
			return TorrentError{Code: c.code, Msg: err.Error()}
		}
	}
	return err
}
