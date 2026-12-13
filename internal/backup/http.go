// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package backup

import (
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/jrand0m/lootarr/internal/api"
	"github.com/jrand0m/lootarr/internal/domain"
)

// Schedule is the backup schedule as the Backups screen shows it.
type Schedule struct {
	Enabled         bool       `json:"enabled"`
	IntervalSeconds int64      `json:"intervalSeconds"`
	Keep            int        `json:"keep"`
	NextRun         *time.Time `json:"nextRun,omitempty"`
	IntervalKey     string     `json:"intervalKey"`
	KeepKey         string     `json:"keepKey"`
	Source          string     `json:"source"`
}

// Schedule describes when backups run and how many are kept.
func (s *Service) Schedule() Schedule {
	sc := Schedule{Enabled: s.o.Interval > 0, IntervalSeconds: int64(s.o.Interval / time.Second), Keep: s.o.Keep,
		IntervalKey: "data.backups.interval", KeepKey: "data.backups.keep", Source: s.o.Source}
	if sc.Enabled && s.o.NextRun != nil {
		sc.NextRun = s.o.NextRun()
	}
	return sc
}

type listBody struct {
	Schedule  Schedule             `json:"schedule"`
	FreeBytes int64                `json:"freeBytes"`
	Command   *domain.CommandState `json:"command,omitempty"`
	Restore   *Record              `json:"restore,omitempty"`
	Archives  []Archive            `json:"archives"`
}

// Mount adds the backup routes.
func (s *Service) Mount(m api.Mounter) {
	api.MountAll(m, map[string]http.HandlerFunc{
		"GET /api/v1/system/backups":                 s.list,
		"POST /api/v1/system/backups":                s.create,
		"GET /api/v1/system/backups/restore":         s.restoreState,
		"DELETE /api/v1/system/backups/restore":      s.cancel,
		"GET /api/v1/system/backups/{name}":          s.download,
		"DELETE /api/v1/system/backups/{name}":       s.delete,
		"POST /api/v1/system/backups/{name}/restore": s.mark,
	})
}

// errorStatus maps service errors to answers.
var errorStatus = []errorAnswer{
	{ErrNotFound, http.StatusNotFound, "not_found"},
	{ErrRunning, http.StatusConflict, "backup_running"},
	{ErrInsufficientSpace, http.StatusInsufficientStorage, "insufficient_space"},
	{ErrRestorePending, http.StatusConflict, "restore_pending"},
	{ErrNotRestorable, http.StatusUnprocessableEntity, "not_restorable"},
	{ErrNoRestore, http.StatusNotFound, "no_restore"},
	{ErrRestoreNotPending, http.StatusConflict, "restore_not_pending"},
	{ErrTransition, http.StatusConflict, "restore_applying"},
}

type errorAnswer struct {
	err    error
	status int
	code   string
}

// writeErr answers err by the first matching entry of errorStatus, else 500.
func writeErr(w http.ResponseWriter, err error) {
	a := errorAnswer{status: http.StatusInternalServerError, code: "internal"}
	if i := slices.IndexFunc(errorStatus, func(e errorAnswer) bool { return errors.Is(err, e.err) }); i >= 0 {
		a = errorStatus[i]
	}
	api.WriteError(w, a.status, a.code, err.Error(), "")
}

func (s *Service) list(w http.ResponseWriter, r *http.Request) {
	archives, err := s.List(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	body := listBody{Schedule: s.Schedule(), FreeBytes: s.o.FreeSpace(s.o.DataDir), Command: s.Command(), Archives: archives}
	if rec, ok, _ := s.Restore(); ok {
		body.Restore = &rec
	}
	api.WriteJSON(w, http.StatusOK, body)
}

func (s *Service) create(w http.ResponseWriter, _ *http.Request) {
	c, err := s.Start(Manual, ByUser)
	if err != nil {
		writeErr(w, err)
		return
	}
	api.WriteJSON(w, http.StatusAccepted, c)
}

// contentTypes of the downloadable files.
var contentTypes = map[Kind]string{Scheduled: "application/gzip", Manual: "application/gzip", PreRestore: "application/gzip",
	PreMigration: "application/vnd.sqlite3"}

// download sends an archive; it holds every stored secret, so a request let
// in only for its private address must sign in first.
func (s *Service) download(w http.ResponseWriter, r *http.Request) {
	if api.AuthMethod(r) == "local" {
		api.WriteError(w, http.StatusForbidden, "password_required", "Downloading a backup needs a signed-in session or the API key", "")
		return
	}
	f, n, err := s.Open(r.PathValue("name"))
	if err != nil {
		writeErr(w, err)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		writeErr(w, err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", contentTypes[n.Kind])
	h.Set("Content-Disposition", `attachment; filename="`+n.File+`"`)
	h.Set("Content-Length", strconv.FormatInt(st.Size(), 10))
	h.Set("Cache-Control", "no-store")
	_, _ = io.CopyN(w, f, st.Size())
}

func (s *Service) delete(w http.ResponseWriter, r *http.Request) {
	if err := s.Delete(r.PathValue("name")); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) restoreState(w http.ResponseWriter, _ *http.Request) {
	rec, ok, err := s.Restore()
	if err == nil && !ok {
		err = ErrNoRestore
	}
	if err != nil {
		writeErr(w, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, rec)
}

func (s *Service) mark(w http.ResponseWriter, r *http.Request) {
	rec, err := s.Mark(r.PathValue("name"), ByUser)
	if err != nil {
		writeErr(w, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, rec)
}

func (s *Service) cancel(w http.ResponseWriter, _ *http.Request) {
	if err := s.Cancel(); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
