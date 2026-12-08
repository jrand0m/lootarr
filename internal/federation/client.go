// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/health"
)

// peerError is a failed call to a peer, with the health class it reports.
type peerError struct {
	class, msg string
}

func (e peerError) Error() string { return e.msg }

// classOf is the health class of a failed round.
func classOf(err error) string {
	var pe peerError
	if errors.As(err, &pe) {
		return pe.class
	}
	if p, ok := pauseOf(err); ok {
		return p.class()
	}
	return health.ClassServerError
}

// peerBase checks a peer's address and returns it without a trailing slash:
// https, or http when the peer is marked insecureLan and every address of
// its host is loopback or private.
func peerBase(p config.FederationPeer, lookup func(string) ([]net.IP, error)) (string, error) {
	u, err := url.Parse(p.URL)
	if err != nil || u.Hostname() == "" {
		return "", fmt.Errorf("peer address %q is not a URL", p.URL)
	}
	switch {
	case u.Scheme == "https":
	case u.Scheme != "http" || !p.InsecureLan:
		return "", fmt.Errorf("peer address %s must be https (http only with insecureLan on a private network)", p.URL)
	case !privateHost(u.Hostname(), lookup):
		return "", fmt.Errorf("peer address %s: insecureLan allows http only for a loopback or private host", p.URL)
	}
	return strings.TrimRight(u.String(), "/"), nil
}

func privateHost(host string, lookup func(string) ([]net.IP, error)) bool {
	ips := []net.IP{net.ParseIP(host)}
	if ips[0] == nil {
		var err error
		if ips, err = lookup(host); err != nil {
			return false
		}
	}
	return len(ips) > 0 && !slices.ContainsFunc(ips, func(ip net.IP) bool { return !ip.IsLoopback() && !ip.IsPrivate() })
}

func (s *Service) lookup() func(string) ([]net.IP, error) {
	if s.d.LookupIP != nil {
		return s.d.LookupIP
	}
	return net.LookupIP
}

// request posts in to a peer's path (gets it when in is nil) and decodes
// the answer into out.
func (s *Service) request(ctx context.Context, p config.FederationPeer, path string, in, out any) error {
	base, err := peerBase(p, s.lookup())
	if err != nil {
		return peerError{health.ClassConfig, err.Error()}
	}
	req, err := newPeerRequest(ctx, base+path, in)
	if err != nil {
		return err
	}
	req.Header.Set(HeaderNode, s.node.id)
	req.Header.Set("Authorization", "Bearer "+p.Token.Value())
	resp, err := s.d.HTTP(p.ID).Do(req)
	if err != nil {
		return peerError{networkClass(err), err.Error()}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return answerError(resp)
	}
	return decodeAnswer(resp, out)
}

func newPeerRequest(ctx context.Context, target string, in any) (*http.Request, error) {
	if in == nil {
		return http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	}
	var body bytes.Buffer
	zw := gzip.NewWriter(&body)
	if err := json.NewEncoder(zw).Encode(in); err != nil {
		return nil, err
	}
	_ = zw.Close()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, &body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Content-Encoding", "gzip")
	return req, nil
}

func networkClass(err error) string {
	var ne net.Error
	if errors.Is(err, context.DeadlineExceeded) || errors.As(err, &ne) && ne.Timeout() {
		return health.ClassTimeout
	}
	return health.ClassUnreachable
}

// answerError reads a peer's error answer.
func answerError(resp *http.Response) error {
	switch resp.StatusCode {
	case http.StatusUnauthorized:
		return peerError{health.ClassAuth, "the peer refused this node's id or token"}
	case http.StatusTooManyRequests:
		return peerError{health.ClassRateLimited, "the peer is limiting requests"}
	}
	var b errorBody
	_ = json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&b)
	if p, ok := refusal(resp.StatusCode, b); ok {
		return p
	}
	return peerError{health.ClassServerError, fmt.Sprintf("peer answered %d %s: %s", resp.StatusCode, b.Error.Code, b.Error.Message)}
}

func decodeAnswer(resp *http.Response, out any) error {
	var src io.Reader = io.LimitReader(resp.Body, maxBody)
	if resp.Header.Get("Content-Encoding") == "gzip" {
		zr, err := gzip.NewReader(src)
		if err != nil {
			return peerError{health.ClassParse, err.Error()}
		}
		src = io.LimitReader(zr, maxBody)
	}
	if err := json.NewDecoder(src).Decode(out); err != nil {
		return peerError{health.ClassParse, "unreadable answer: " + err.Error()}
	}
	return nil
}
