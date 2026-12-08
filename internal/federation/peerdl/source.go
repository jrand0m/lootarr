// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package peerdl

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
)

// ManifestFile is one file of a unit as the peer lists it.
type ManifestFile struct {
	Index  int    `json:"index"`
	Name   string `json:"name"` // relative to the unit's folder
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// Manifest is what a peer holds for one unit. The ETag changes when the files do.
type Manifest struct {
	Item    string         `json:"item"`
	Unit    string         `json:"unit"`
	Release string         `json:"release"`
	Quality string         `json:"quality"`
	ETag    string         `json:"etag"`
	Files   []ManifestFile `json:"files"`
}

// Size is the total size of the unit's files.
func (m Manifest) Size() int64 {
	var n int64
	for _, f := range m.Files {
		n += f.Size
	}
	return n
}

// Source is the peer a unit is read from.
type Source interface {
	Manifest(ctx context.Context) (Manifest, error)
	// Range reads n bytes of f from off, for the manifest version etag; the
	// caller closes the reader.
	Range(ctx context.Context, f ManifestFile, etag string, off, n int64) (io.ReadCloser, error)
}

// What a peer can answer besides data.
var (
	ErrNotFound    = errors.New("peer has no files for the unit")
	ErrPreparing   = errors.New("peer is still preparing the manifest")
	ErrETagChanged = errors.New("peer's files changed")

	errUnexpectedStatus = errors.New("unexpected answer from the peer")
)

// Doer sends an HTTP request (the peer-scoped client in production).
type Doer interface {
	Do(*http.Request) (*http.Response, error)
}

// HTTPSource reads a unit over the peers' HTTP API.
type HTTPSource struct {
	doer            Doer
	base, node, tok string
	item, unit      string
	itemPath, unitQ string
}

// NewHTTPSource reads unit of item from the peer at base, authenticating as node with token.
func NewHTTPSource(d Doer, base, node, token, item, unit string) *HTTPSource {
	return &HTTPSource{doer: d, base: base, node: node, tok: token, item: item, unit: unit,
		itemPath: "/federation/v1/items/" + url.PathEscape(item), unitQ: url.Values{"unit": {unit}}.Encode()}
}

func (s *HTTPSource) get(ctx context.Context, path string, header http.Header) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.base+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header = http.Header{}
	for k, v := range header {
		req.Header[k] = v
	}
	req.Header.Set("X-Lootarr-Node", s.node)
	req.Header.Set("Authorization", "Bearer "+s.tok)
	return s.doer.Do(req)
}

// Manifest reads the unit's manifest.
func (s *HTTPSource) Manifest(ctx context.Context) (Manifest, error) {
	resp, err := s.get(ctx, s.itemPath+"/manifest?"+s.unitQ, nil)
	if err != nil {
		return Manifest{}, err
	}
	defer resp.Body.Close()
	if err := statusError(resp.StatusCode, http.StatusOK); err != nil {
		return Manifest{}, err
	}
	var m Manifest
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&m); err != nil {
		return Manifest{}, fmt.Errorf("manifest: %w", err)
	}
	return m, nil
}

// Range reads one range of a file; the peer answers 206 or 412 when its files changed.
func (s *HTTPSource) Range(ctx context.Context, f ManifestFile, etag string, off, n int64) (io.ReadCloser, error) {
	q := url.Values{"unit": {s.unit}, "etag": {etag}}.Encode()
	h := http.Header{"Range": {fmt.Sprintf("bytes=%d-%d", off, off+n-1)}}
	resp, err := s.get(ctx, s.itemPath+"/files/"+strconv.Itoa(f.Index)+"?"+q, h)
	if err != nil {
		return nil, err
	}
	if err := statusError(resp.StatusCode, http.StatusPartialContent); err != nil {
		resp.Body.Close()
		return nil, err
	}
	return struct {
		io.Reader
		io.Closer
	}{io.LimitReader(resp.Body, n), resp.Body}, nil
}

func statusError(got, want int) error {
	switch {
	case got == want:
		return nil
	case got == http.StatusNotFound:
		return ErrNotFound
	case got == http.StatusAccepted && want == http.StatusOK:
		return ErrPreparing
	case got == http.StatusPreconditionFailed:
		return ErrETagChanged
	}
	return fmt.Errorf("%w: status %d", errUnexpectedStatus, got)
}
