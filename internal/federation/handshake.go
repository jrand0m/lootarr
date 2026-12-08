// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/jrand0m/lootarr/internal/health"
)

// Why sync with a peer is paused; kept on the peer's row until a hello
// between the two says otherwise.
const (
	pauseMode     = "mode_mismatch"
	pauseVersion  = "version"
	pauseIdentity = "identity"
)

// pause is a reason not to sync with a peer.
type pause struct {
	reason, msg string
}

func (p pause) Error() string { return p.msg }

// class is the health class the pause reports.
func (p pause) class() string {
	if p.reason == pauseIdentity {
		return health.ClassIdentityMismatch
	}
	return health.ClassConfig
}

// codes are the error codes of the pauses a server answers with.
var codes = map[string]string{pauseVersion: "version_unsupported", pauseMode: "mode_mismatch"}

// major is the major part of a "major.minor" version; false when malformed.
func major(v string) (string, bool) {
	maj, minor, ok := strings.Cut(v, ".")
	if !ok || !digits(maj) || !digits(minor) {
		return "", false
	}
	return maj, true
}

func digits(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}

// incompatible says why a peer's hello rules out syncing with this node;
// nil when it does not (pure).
func incompatible(mine, theirs Hello) *pause {
	want, _ := major(mine.Protocol)
	if got, ok := major(theirs.Protocol); !ok || got != want {
		return &pause{pauseVersion, fmt.Sprintf("%s speaks protocol %q, %s speaks %s: sync paused",
			theirs.Node, theirs.Protocol, mine.Node, mine.Protocol)}
	}
	if theirs.Mode != mine.Mode {
		return &pause{pauseMode, fmt.Sprintf("%s runs %s, %s runs %s: sync paused until both run the same membership mode",
			theirs.Node, theirs.Mode, mine.Node, mine.Mode)}
	}
	return nil
}

// checkAnswer checks the hello a peer answered with: the node it names
// must be the peer called, and it must be compatible (pure).
func checkAnswer(peer string, mine, theirs Hello) error {
	if theirs.Node != peer {
		return pause{pauseIdentity, fmt.Sprintf("the address of peer %s answers as node %q: sync paused", peer, theirs.Node)}
	}
	if p := incompatible(mine, theirs); p != nil {
		return *p
	}
	return nil
}

// refusal reads a peer's refusal to sync; false for any other answer.
func refusal(status int, b errorBody) (pause, bool) {
	for reason, code := range codes {
		if status == http.StatusConflict && b.Error.Code == code {
			return pause{reason, "the peer refused to sync: " + b.Error.Message}, true
		}
	}
	return pause{}, false
}

// pauseOf is the pause err carries.
func pauseOf(err error) (pause, bool) {
	var p pause
	return p, errors.As(err, &p)
}

// refuse pauses a peer whose hello rules out syncing, reports it and
// answers 409.
func (s *Service) refuse(w http.ResponseWriter, r *http.Request, peer string, p pause) {
	err := s.do(r.Context(), CmdSyncRound, func(ctx context.Context) error { return s.setPaused(ctx, peer, p.reason) })
	if err != nil {
		writeFailure(w, err)
		return
	}
	s.d.Health.Fail(PeerRef(peer), p.class(), p.msg)
	writeError(w, apiError{http.StatusConflict, codes[p.reason], p.msg})
}

// setPaused keeps why sync with peer is paused (worker).
func (s *Service) setPaused(ctx context.Context, peer, reason string) error {
	row, err := s.peerRow(ctx, peer)
	if err != nil {
		return err
	}
	row.Paused = reason
	return s.d.Store.PutPeer(ctx, row)
}

// refusedPaused answers 409 to a replication request of a peer paused for
// its version or mode; it reports whether it answered.
func (s *Service) refusedPaused(w http.ResponseWriter, r *http.Request, peer string) bool {
	row, err := s.peerRow(r.Context(), peer)
	if err != nil {
		writeFailure(w, err)
		return true
	}
	code, refused := codes[row.Paused]
	if refused {
		writeError(w, apiError{http.StatusConflict, code, "sync with this node is paused until a hello resolves " + row.Paused})
	}
	return refused
}

// pushable says, per peer, whether local changes may be pushed to it
// directly: it said hello in this node's mode and is not paused. Any other
// peer gets a full round, which says hello first.
func (s *Service) pushable(ctx context.Context) (map[string]bool, map[string]bool, error) {
	rows, err := s.d.Store.Peers(ctx)
	ready, paused := map[string]bool{}, map[string]bool{}
	for _, r := range rows {
		ready[r.NodeID] = r.Paused == "" && r.Mode == string(s.node.mode)
		paused[r.NodeID] = r.Paused != ""
	}
	return ready, paused, err
}
