// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package logbook

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/jrand0m/lootarr/internal/api"
)

// MaxReadLimit is the most lines one read returns.
const MaxReadLimit = 10000

// routes serve the recent lines, the live tail and the log file.
type routes struct {
	b     *Book
	ping  time.Duration // heartbeat of the live tail
	flush time.Duration // the tail writes at most this often
	now   func() time.Time
}

// Mount adds the log routes.
func (b *Book) Mount(m api.Mounter) {
	routes{b: b, ping: 15 * time.Second, flush: 100 * time.Millisecond, now: time.Now}.mount(m)
}

func (rt routes) mount(m api.Mounter) {
	m.Handle("GET /api/v1/system/logs", rt.read)
	m.Handle("GET /api/v1/system/logs/stream", rt.stream)
	m.Handle("GET /api/v1/system/logs/file", rt.file)
}

// filterOf reads level and module, and for reads text, since and limit.
func filterOf(r *http.Request) (Filter, string, string) {
	q := r.URL.Query()
	f := Filter{Module: q.Get("module"), Text: q.Get("text"), Limit: MaxReadLimit}
	if s := q.Get("level"); s != "" {
		lv, ok := ParseLevel(s)
		if !ok {
			return f, "invalid_level", "level"
		}
		f.MinLevel = lv
	}
	f.Since, _ = strconv.ParseUint(q.Get("since"), 10, 64)
	if s := q.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > MaxReadLimit {
			return f, "invalid_limit", "limit"
		}
		f.Limit = n
	}
	return f, "", ""
}

func badFilter(w http.ResponseWriter, code, field string) {
	msg := map[string]string{"level": "level must be debug, info, warn or error", "limit": "limit must be from 1 to 10000"}[field]
	api.WriteError(w, http.StatusBadRequest, code, msg, field)
}

type fileInfo struct {
	Available bool  `json:"available"`
	SizeBytes int64 `json:"sizeBytes"`
}

// read answers line by line, so a full buffer is never encoded at once.
func (rt routes) read(w http.ResponseWriter, r *http.Request) {
	f, code, field := filterOf(r)
	if code != "" {
		badFilter(w, code, field)
		return
	}
	lines, dropped, next := rt.b.Read(f)
	_, size, ok := rt.b.File()
	head, _ := json.Marshal(map[string]any{"next": next, "dropped": dropped, "modules": rt.b.Modules(),
		"file": fileInfo{Available: ok, SizeBytes: size}})
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	out := bufio.NewWriterSize(w, 32<<10)
	_, _ = out.Write(append(head[:len(head)-1], `,"lines":[`...))
	var line []byte
	for i, l := range lines {
		line = l.AppendJSON(line[:0])
		if i > 0 {
			_ = out.WriteByte(',')
		}
		_, _ = out.Write(line)
	}
	_, _ = out.WriteString("]}\n")
	_ = out.Flush()
}

// stream is the live tail: Server-Sent Events while the request is open.
func (rt routes) stream(w http.ResponseWriter, r *http.Request) {
	f, code, field := filterOf(r)
	if code != "" {
		badFilter(w, code, field)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		api.WriteError(w, http.StatusInternalServerError, "no_streaming", "streaming is not supported here", "")
		return
	}
	sub, err := rt.b.Subscribe(Filter{MinLevel: f.MinLevel, Module: f.Module})
	if errors.Is(err, ErrTooManyTails) {
		api.WriteError(w, http.StatusTooManyRequests, "too_many_tails", "close another log tab first", "")
		return
	}
	defer sub.Close()
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no")
	_, _ = io.WriteString(w, "retry: 3000\n\n")
	flusher.Flush()
	rt.pump(r, w, flusher, sub)
}

// pump writes lines as they come and flushes at most every rt.flush.
func (rt routes) pump(r *http.Request, w io.Writer, flusher http.Flusher, sub *Sub) {
	ping := time.NewTicker(rt.ping)
	defer ping.Stop()
	tick := time.NewTicker(rt.flush)
	defer tick.Stop()
	dirty := false
	var buf []byte
	for {
		select {
		case <-r.Context().Done():
			return
		case l := <-sub.C:
			buf = appendEvent(buf[:0], sub.TakeDropped(), l)
			_, _ = w.Write(buf)
			dirty = true
		case <-tick.C:
			if dirty {
				flusher.Flush()
				dirty = false
			}
		case <-ping.C:
			_, _ = io.WriteString(w, ": ping\n\n")
			flusher.Flush()
			dirty = false
		}
	}
}

func appendEvent(b []byte, dropped uint64, l *Line) []byte {
	if dropped > 0 {
		b = strconv.AppendUint(append(b, "event: gap\ndata: {\"dropped\":"...), dropped, 10)
		b = append(b, "}\n\n"...)
	}
	b = l.AppendJSON(append(b, "event: line\ndata: "...))
	return append(b, "\n\n"...)
}

// file sends the current log file as an attachment.
func (rt routes) file(w http.ResponseWriter, _ *http.Request) {
	path, size, ok := rt.b.File()
	var f *os.File
	var err error
	if ok {
		f, err = os.Open(path)
	}
	if !ok || err != nil {
		api.WriteError(w, http.StatusNotFound, "no_log_file", "lootarr writes no log file now", "")
		return
	}
	defer f.Close()
	name := "lootarr-" + rt.now().UTC().Format("20060102T150405Z") + ".log"
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	_, _ = io.CopyN(w, f, size)
}
