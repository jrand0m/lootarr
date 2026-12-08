// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package catalogue

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
)

// maxRedirects bounds the redirects one catalogue download follows.
const maxRedirects = 5

// revalidate is a cached ETag and the host that issued it; it is sent only
// to that host.
type revalidate struct{ etag, host string }

func (rv revalidate) on(u *url.URL) bool { return rv.etag != "" && rv.host == u.Host }

// get sends a GET for addr and follows redirects the way a release download
// page hands its files to an asset host: at most maxRedirects, http and https
// only, and never from an https address down to plain http. Every hop is a
// new request through doer, so whatever doer enforces for one host (the
// outbound allow list, the private-address guard, per-host limits, health)
// applies to each host on the way. Only the conditional header is ever set,
// and only on the host that gave the ETag. It returns the final response and
// the address that answered it.
func get(ctx context.Context, doer Doer, addr *url.URL, rv revalidate) (*http.Response, *url.URL, error) {
	trail := hops{start: addr, seen: map[string]bool{addr.String(): true}}
	for at, hop := addr, 0; ; hop++ {
		resp, err := send(ctx, doer, at, rv)
		if err != nil || !redirected(resp.StatusCode) {
			return resp, at, err
		}
		resp.Body.Close()
		if at, err = trail.next(at, resp.Header.Get("Location"), hop); err != nil {
			return nil, nil, err
		}
	}
}

func send(ctx context.Context, doer Doer, u *url.URL, rv revalidate) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	if rv.on(u) {
		req.Header.Set("If-None-Match", rv.etag)
	}
	return doer.Do(req)
}

func redirected(code int) bool {
	switch code {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		return true
	}
	return false
}

// hops are the addresses one download went through.
type hops struct {
	start *url.URL
	seen  map[string]bool
}

// next checks the redirect numbered hop (from 0) from the address from to
// location (pure apart from recording the address).
func (h hops) next(from *url.URL, location string, hop int) (*url.URL, error) {
	if hop >= maxRedirects {
		return nil, fmt.Errorf("redirected more than %d times", maxRedirects)
	}
	if location == "" {
		return nil, errors.New("redirect without a Location")
	}
	to, err := from.Parse(location)
	if err != nil {
		return nil, fmt.Errorf("redirect to a bad address: %w", err)
	}
	if err := schemeAllowed(h.start.Scheme, to.Scheme); err != nil {
		return nil, err
	}
	if h.seen[to.String()] {
		return nil, fmt.Errorf("redirects in a loop (back to %s)", to.Host)
	}
	h.seen[to.String()] = true
	return to, nil
}

// schemeAllowed keeps a download on https once it started there; a catalogue
// configured with a plain http address may stay on http.
func schemeAllowed(start, to string) error {
	switch {
	case to == "https", to == "http" && start == "http":
		return nil
	case to == "http":
		return errors.New("redirected from https to plain http (refused)")
	}
	return fmt.Errorf("redirected to an unsupported %q address", to)
}
