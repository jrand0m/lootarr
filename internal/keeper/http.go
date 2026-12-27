// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package keeper

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/jrand0m/lootarr/internal/api"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/lifecycle"
	"github.com/jrand0m/lootarr/internal/queue"
	"github.com/jrand0m/lootarr/internal/store"
)

// Mount registers the torrent routes:
//
//	GET    /api/v1/torrents                      ?client=&grabbed=&inClient=&q=&cursor=&limit=
//	GET    /api/v1/torrents/{id}                 one record with its magnet
//	GET    /api/v1/torrents/{id}/metadata        the .torrent file
//	DELETE /api/v1/torrents/{id}                 forget the record
//	POST   /api/v1/torrents/{id}/redownload      add it to its client again
//	GET    /api/v1/torrents/cleanup              ?client=&check=0|1
//	GET    /api/v1/torrents/redundant            ?client=   what the repeat removal would do
//	POST   /api/v1/torrents/cleanup/{group}      {client, expect, only?}
//	GET    /api/v1/torrents/offers               ?state=open|accepted|dismissed|superseded|all
//	POST   /api/v1/torrents/offers/{id}/{answer} accept|dismiss
func (s *Service) Mount(m api.Mounter) {
	api.MountAll(m, map[string]http.HandlerFunc{
		"GET /api/v1/torrents":               s.httpList,
		"GET /api/v1/torrents/cleanup":       s.httpCleanup,
		"GET /api/v1/torrents/redundant":     s.httpRepeats,
		"GET /api/v1/torrents/offers":        s.httpOffers,
		"GET /api/v1/torrents/{id}":          s.httpDetail,
		"GET /api/v1/torrents/{id}/metadata": s.httpMetadata,
		"DELETE /api/v1/torrents/{id}":       s.httpForget,
		// one pattern for /cleanup/{group} and /{id}/redownload: the two
		// would otherwise overlap
		"POST /api/v1/torrents/{id}/{action}":        s.httpPost,
		"POST /api/v1/torrents/offers/{id}/{answer}": s.httpAnswer,
	})
}

// recordJSON is a record as the archive lists it: never its magnet.
type recordJSON struct {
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

func recordOf(r store.TorrentRecord) recordJSON {
	trackers := r.Trackers
	if trackers == nil {
		trackers = []string{}
	}
	return recordJSON{ID: r.ID, Client: r.Client, InfoHash: r.InfoHash, Name: r.Name, Size: r.Size, Category: r.Category,
		Private: r.Private, Trackers: trackers, Phase: r.Phase, CompletedOn: r.CompletedOn, Grabbed: r.DownloadID != 0,
		DownloadID: r.DownloadID, FirstSeen: r.FirstSeen, LastSeen: r.LastSeen, InClient: r.InClient, Metadata: r.Metadata,
		Verdict: r.Verdict, Removal: r.Removal}
}

// detailJSON is one record with its magnet, files and download.
type detailJSON struct {
	recordJSON
	Magnet   string           `json:"magnet"`
	Files    []lifecycle.File `json:"files"`
	Download *downloadJSON    `json:"download,omitempty"`
}

type downloadJSON struct {
	ID    int64                `json:"id"`
	State domain.DownloadState `json:"state"`
}

func (s *Service) detailOf(ctx context.Context, r store.TorrentRecord) detailJSON {
	out := detailJSON{recordJSON: recordOf(r), Magnet: r.Magnet, Files: r.Files}
	if d, ok, _ := s.d.Downloads.Download(ctx, r.DownloadID); ok {
		out.Download = &downloadJSON{ID: d.ID, State: d.State}
	}
	return out
}

func (s *Service) httpList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := store.TorrentFilter{Client: q.Get("client"), Query: q.Get("q")}
	var err1, err2 error
	f.Grabbed, err1 = optionalBool(q.Get("grabbed"))
	f.InClient, err2 = optionalBool(q.Get("inClient"))
	limit, err3 := strconv.Atoi(cmp.Or(q.Get("limit"), "50"))
	if err := errors.Join(err1, err2, err3); err != nil || limit < 1 || limit > 200 {
		api.WriteError(w, http.StatusBadRequest, "invalid", "grabbed and inClient must be true or false, limit 1..200", "")
		return
	}
	recs, next, err := s.Archive(r.Context(), f, q.Get("cursor"), limit)
	if err != nil {
		writeErr(w, err)
		return
	}
	items := make([]recordJSON, len(recs))
	for i, rec := range recs {
		items[i] = recordOf(rec)
	}
	body := map[string]any{"items": items}
	if next != "" {
		body["nextCursor"] = next
	}
	api.WriteJSON(w, http.StatusOK, body)
}

// optionalBool reads an optional true|false parameter.
func optionalBool(v string) (*bool, error) {
	if v == "" {
		return nil, nil
	}
	b, err := strconv.ParseBool(v)
	return &b, err
}

// pathID reads a numeric path value.
func pathID(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil {
		api.WriteError(w, http.StatusBadRequest, "invalid", name+" must be a number", name)
	}
	return id, err == nil
}

func (s *Service) httpDetail(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	rec, err := s.Torrent(r.Context(), id)
	if err != nil {
		writeErr(w, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, s.detailOf(r.Context(), rec))
}

func (s *Service) httpMetadata(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	b, err := s.Metadata(r.Context(), id)
	if err != nil {
		writeErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/x-bittorrent")
	w.Header().Set("Content-Disposition", `attachment; filename="`+strconv.FormatInt(id, 10)+`.torrent"`)
	_, _ = w.Write(b)
}

func (s *Service) httpForget(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if err := s.Forget(r.Context(), id); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// httpPost serves POST /torrents/cleanup/{group} and /torrents/{id}/redownload.
func (s *Service) httpPost(w http.ResponseWriter, r *http.Request) {
	if r.PathValue("id") == "cleanup" {
		s.httpConfirm(w, r, lifecycle.GroupKey(r.PathValue("action")))
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if r.PathValue("action") != "redownload" {
		api.WriteError(w, http.StatusNotFound, "not_found", "action must be redownload", "action")
		return
	}
	readd, err := s.Redownload(r.Context(), id)
	if err != nil {
		writeErr(w, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, readd)
}

func (s *Service) httpCleanup(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	client := q.Get("client")
	if client == "" {
		api.WriteError(w, http.StatusBadRequest, "invalid", "client is required", "client")
		return
	}
	check := q.Get("check") == "1" || q.Get("check") == "true"
	v, err := s.Cleanup(r.Context(), domain.ObjectKey(client), check)
	if err != nil {
		writeErr(w, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, v)
}

func (s *Service) httpRepeats(w http.ResponseWriter, r *http.Request) {
	rep, err := s.Repeats(r.Context(), r.URL.Query().Get("client"))
	if err != nil {
		writeErr(w, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, rep)
}

type confirmBody struct {
	Client string  `json:"client"`
	Expect int     `json:"expect"`
	Only   []int64 `json:"only"`
}

func (s *Service) httpConfirm(w http.ResponseWriter, r *http.Request, group lifecycle.GroupKey) {
	var body confirmBody
	if !api.DecodeJSON(w, r, &body) {
		return
	}
	res, err := s.ConfirmCleanup(r.Context(), domain.ObjectKey(body.Client), group, body.Expect, body.Only)
	if err != nil {
		writeErr(w, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, res)
}

// offerStates are the states the offer list filters by.
var offerStates = map[string]bool{OfferOpen: true, OfferAccepted: true, OfferDismissed: true, OfferSuperseded: true, "all": true}

func (s *Service) httpOffers(w http.ResponseWriter, r *http.Request) {
	state := cmp.Or(r.URL.Query().Get("state"), OfferOpen)
	if !offerStates[state] {
		api.WriteError(w, http.StatusBadRequest, "invalid", "state must be open, accepted, dismissed, superseded or all", "state")
		return
	}
	offers, err := s.Offers(r.Context(), state)
	if err != nil {
		writeErr(w, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, offers)
}

func (s *Service) httpAnswer(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	answer := r.PathValue("answer")
	if answer != "accept" && answer != "dismiss" {
		api.WriteError(w, http.StatusNotFound, "not_found", "answer must be accept or dismiss", "answer")
		return
	}
	_, readd, err := s.AnswerOffer(r.Context(), id, answer == "accept")
	switch {
	case err != nil:
		writeErr(w, err)
	case readd != nil:
		api.WriteJSON(w, http.StatusOK, readd)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// errorStatuses map the keeper's errors to statuses and codes, first match
// wins.
var errorStatuses = []struct {
	err    error
	status int
	code   string
}{
	{ErrNotFound, http.StatusNotFound, "not_found"},
	{ErrUnknownGroup, http.StatusNotFound, "not_found"},
	{ErrConflict, http.StatusConflict, "conflict"},
	{ErrOfferClosed, http.StatusConflict, "offer_closed"},
	{ErrNoMagnet, http.StatusUnprocessableEntity, "no_magnet"},
	{ErrUnavailable, http.StatusServiceUnavailable, "unavailable"},
	{store.ErrBadCursor, http.StatusBadRequest, "invalid"},
	{domain.ErrStorageAway, http.StatusServiceUnavailable, "storage_away"},
	{queue.ErrNoDownloader, http.StatusServiceUnavailable, "no_downloader"},
}

// changedJSON is the 409 of a cleanup whose group changed: the new count
// travels in the error and at the top.
type changedJSON struct {
	Error struct {
		api.ErrorDetail
		Removable int `json:"removable"`
	} `json:"error"`
	Removable int `json:"removable"`
}

func writeErr(w http.ResponseWriter, err error) {
	var changed CleanupChanged
	var mode domain.ModeError
	switch {
	case errors.As(err, &changed):
		var body changedJSON
		body.Error.ErrorDetail = api.ErrorDetail{Code: "cleanup_changed", Message: err.Error()}
		body.Error.Removable, body.Removable = changed.Removable, changed.Removable
		api.WriteJSON(w, http.StatusConflict, body)
		return
	case errors.As(err, &mode):
		api.WriteError(w, http.StatusConflict, "kind_mode", err.Error(), "")
		return
	}
	for _, e := range errorStatuses {
		if errors.Is(err, e.err) {
			api.WriteError(w, e.status, e.code, err.Error(), "")
			return
		}
	}
	api.WriteError(w, http.StatusInternalServerError, "internal", err.Error(), "")
}
