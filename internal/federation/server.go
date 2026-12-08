// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/store"
)

// Protocol is the peer protocol version this node speaks (major.minor).
const Protocol = "1.0"

// Wire limits.
const (
	pageSize = 500     // changes per request or answer
	maxBody  = 8 << 20 // request body, after decompression
)

// Hello is the document both sides of a hello send: who they are, what they
// share with the other side, and what they have seen.
type Hello struct {
	Node     string             `json:"node"`
	Name     string             `json:"name,omitempty"`
	Protocol string             `json:"protocol"`
	Mode     crdt.Mode          `json:"mode"`
	Kinds    []domain.MediaKind `json:"kinds"`
	Vector   crdt.VersionVector `json:"vector"`
	Floor    crdt.VersionVector `json:"floor"`
}

type deltasRequest struct {
	Deltas []crdt.Delta `json:"deltas"`
}

type vectorBody struct {
	Vector crdt.VersionVector `json:"vector"`
}

type syncResponse struct {
	Deltas   []crdt.Delta       `json:"deltas"`
	More     bool               `json:"more"`
	Snapshot []domain.MediaKind `json:"snapshot,omitempty"`
	Vector   crdt.VersionVector `json:"vector"`
}

type errorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// apiError is an error answer.
type apiError struct {
	status        int
	code, message string
}

func (e apiError) Error() string { return e.code + ": " + e.message }

func badRequest(err error) apiError {
	return apiError{http.StatusBadRequest, "bad_request", err.Error()}
}

var errTooLarge = apiError{http.StatusRequestEntityTooLarge, "bad_request", "request body too large"}

// Handler serves the peer API under /federation/v1. It answers 404 while the
// federation is not running.
func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /federation/v1/hello", s.peerRoute(s.serveHello))
	mux.HandleFunc("POST /federation/v1/deltas", s.peerRoute(s.serveDeltas))
	mux.HandleFunc("POST /federation/v1/sync", s.peerRoute(s.serveSync))
	mux.HandleFunc("GET /federation/v1/state", s.peerRoute(s.serveState))
	s.fileRoutes(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.running() {
			http.NotFound(w, r)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func (s *Service) serveHello(w http.ResponseWriter, r *http.Request, peer string) {
	var in Hello
	if !readJSON(w, r, &in) {
		return
	}
	if in.Node != peer {
		writeError(w, badRequest(errors.New("the body names another node than the "+HeaderNode+" header")))
		return
	}
	if p := incompatible(Hello{Node: s.node.id, Protocol: Protocol, Mode: s.node.mode}, in); p != nil {
		s.refuse(w, r, peer, *p)
		return
	}
	kinds := s.sharedWith(peer)
	err := s.do(r.Context(), CmdSyncRound, func(ctx context.Context) error { return s.recordHello(ctx, peer, in, kinds) })
	if err != nil {
		writeFailure(w, err)
		return
	}
	out, err := s.hello(r.Context(), peer)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, r, out)
}

// hello is this node's hello document for peer.
func (s *Service) hello(ctx context.Context, peer string) (Hello, error) {
	cfg := s.d.Config()
	kinds := s.sharedWith(peer)
	seen, err := s.seen(ctx, kinds)
	if err != nil {
		return Hello{}, err
	}
	floor, err := s.d.Store.Floor(ctx)
	if err != nil {
		return Hello{}, err
	}
	return Hello{Node: s.node.id, Name: cfg.Node.Name, Protocol: Protocol, Mode: s.node.mode, Kinds: kinds,
		Vector: seen, Floor: vectorOf(floor).Only(kinds...)}, nil
}

// recordHello keeps a peer's runtime state and its seen vector as its
// acknowledgement (worker).
func (s *Service) recordHello(ctx context.Context, peer string, in Hello, kinds []domain.MediaKind) error {
	row, err := s.peerRow(ctx, peer)
	if err != nil {
		return err
	}
	if row.FirstHello == "" {
		row.FirstHello = s.clock.Now().UTC().Format(time.RFC3339)
	}
	if row.Paused != "" {
		s.d.Health.OK(PeerRef(peer)) // the hello resolved the pause
	}
	kindsJSON, _ := json.Marshal(in.Kinds)
	row.Mode, row.Protocol, row.Kinds, row.Paused = string(in.Mode), in.Protocol, string(kindsJSON), ""
	row.Forgotten = false // a forgotten peer that says hello is a peer again
	if err := s.d.Store.PutPeer(ctx, row); err != nil {
		return err
	}
	return s.acknowledge(ctx, peer, in.Vector.Only(kinds...))
}

// peerRow is a peer's stored state, or a new one.
func (s *Service) peerRow(ctx context.Context, peer string) (store.FedPeer, error) {
	rows, err := s.d.Store.Peers(ctx)
	if err != nil {
		return store.FedPeer{}, err
	}
	for _, p := range rows {
		if p.NodeID == peer {
			return p, nil
		}
	}
	return store.FedPeer{NodeID: peer, Kinds: "[]"}, nil
}

// acknowledge raises what this node knows peer has seen (worker).
func (s *Service) acknowledge(ctx context.Context, peer string, v crdt.VersionVector) error {
	return s.d.Store.SetVector(ctx, peer, storedVector(v))
}

func (s *Service) serveDeltas(w http.ResponseWriter, r *http.Request, peer string) {
	var in deltasRequest
	if s.refusedPaused(w, r, peer) || !readJSON(w, r, &in) {
		return
	}
	if len(in.Deltas) > pageSize {
		writeError(w, badRequest(errors.New("too many changes in one request")))
		return
	}
	ack, err := s.Merge(r.Context(), peer, in.Deltas)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, r, vectorBody{Vector: ack})
}

func (s *Service) serveSync(w http.ResponseWriter, r *http.Request, peer string) {
	var in vectorBody
	if s.refusedPaused(w, r, peer) || !readJSON(w, r, &in) {
		return
	}
	kinds := s.sharedWith(peer)
	caller := in.Vector.Only(kinds...)
	err := s.do(r.Context(), CmdSyncRound, func(ctx context.Context) error { return s.acknowledge(ctx, peer, caller) })
	if err != nil {
		writeFailure(w, err)
		return
	}
	out, err := s.changesFor(r.Context(), caller, kinds)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, r, out)
}

// changesFor is one page of the changes a caller with vector lacks, the
// kinds it must fetch as full state, and this node's vector.
func (s *Service) changesFor(ctx context.Context, caller crdt.VersionVector, kinds []domain.MediaKind) (syncResponse, error) {
	rows, err := s.d.Store.ChangesAfter(ctx, storedVector(caller), kinds, pageSize+1)
	if err != nil {
		return syncResponse{}, err
	}
	out := syncResponse{More: len(rows) > pageSize}
	if out.Deltas, err = deltasOf(rows[:min(len(rows), pageSize)]); err != nil {
		return syncResponse{}, err
	}
	floor, err := s.d.Store.Floor(ctx)
	if err != nil {
		return syncResponse{}, err
	}
	out.Snapshot = belowFloor(caller, vectorOf(floor).Only(kinds...))
	out.Vector, err = s.seen(ctx, kinds)
	return out, err
}

// deltasOf reads logged changes.
func deltasOf(rows []store.FedChange) ([]crdt.Delta, error) {
	out := make([]crdt.Delta, len(rows))
	for i, c := range rows {
		if err := json.Unmarshal([]byte(c.Delta), &out[i]); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// belowFloor lists, in order, the kinds with a stream the caller has seen
// less of than this node's floor: their deltas are gone, only full state
// can bring the caller up to date.
func belowFloor(caller, floor crdt.VersionVector) []domain.MediaKind {
	var out []domain.MediaKind
	for st, n := range floor {
		if caller[st] < n && !slices.Contains(out, st.Kind) {
			out = append(out, st.Kind)
		}
	}
	slices.Sort(out)
	return out
}

// readJSON decodes a request body of at most maxBody bytes (after gzip);
// on failure it has answered.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	body, err := readBody(w, r)
	if err == nil {
		if jerr := json.Unmarshal(body, v); jerr != nil {
			err = badRequest(jerr)
		}
	}
	if err != nil {
		writeFailure(w, err)
		return false
	}
	return true
}

func readBody(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	var src io.Reader = http.MaxBytesReader(w, r.Body, maxBody)
	if r.Header.Get("Content-Encoding") == "gzip" {
		zr, err := gzip.NewReader(src)
		if err != nil {
			return nil, badRequest(err)
		}
		src = zr
	}
	body, err := io.ReadAll(io.LimitReader(src, maxBody+1))
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &tooBig) || len(body) > maxBody:
		return nil, errTooLarge
	case err != nil:
		return nil, badRequest(err)
	}
	return body, nil
}

// writeFailure answers an error: an apiError as itself, a kind not shared
// as 400, anything else as 500.
func writeFailure(w http.ResponseWriter, err error) {
	var ae apiError
	switch {
	case errors.As(err, &ae):
	case errors.Is(err, ErrKindNotShared):
		ae = apiError{http.StatusBadRequest, "kind_not_shared", err.Error()}
	default:
		ae = apiError{http.StatusInternalServerError, "internal", "the change could not be stored"}
	}
	writeError(w, ae)
}

func writeError(w http.ResponseWriter, e apiError) {
	var b errorBody
	b.Error.Code, b.Error.Message = e.code, e.message
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(e.status)
	_ = json.NewEncoder(w).Encode(b)
}

// writeJSON answers 200 with v, gzip-encoded when the caller accepts it.
func writeJSON(w http.ResponseWriter, r *http.Request, v any) {
	w.Header().Set("Content-Type", "application/json")
	if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		_ = json.NewEncoder(w).Encode(v)
		return
	}
	w.Header().Set("Content-Encoding", "gzip")
	zw := gzip.NewWriter(w)
	_ = json.NewEncoder(zw).Encode(v)
	_ = zw.Close()
}
