// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package peerdl

import (
	"context"
	"errors"
	"io"
	"testing"
)

func TestHTTPSourceReadsTheManifest(t *testing.T) {
	a := randomFile("CD1/01.flac", 1000, 1)
	p := newPeer(t, a, randomFile("02.flac", 10, 2))
	m, err := p.source().Manifest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if m.ETag != "e1" || len(m.Files) != 2 || m.Files[0].Name != "CD1/01.flac" || m.Files[0].Size != 1000 || m.Files[0].SHA256 != sum(a.data) {
		t.Fatalf("manifest = %+v", m)
	}
	if got := p.auth[0]; got != "me|Bearer tok" {
		t.Fatalf("credentials = %q", got)
	}
}

func TestHTTPSourceReadsARange(t *testing.T) {
	f := randomFile("a", 100, 1)
	p := newPeer(t, f)
	m, _ := p.source().Manifest(context.Background())
	rc, err := p.source().Range(context.Background(), m.Files[0], m.ETag, 10, 20)
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	got, _ := io.ReadAll(rc)
	sameBytes(t, got, f.data[10:30])
	if h := p.rangeHeaders(); len(h) != 1 || h[0] != "bytes=10-29" {
		t.Fatalf("range header = %v", h)
	}
}

func TestHTTPSourceMapsStatuses(t *testing.T) {
	p := newPeer(t, randomFile("a", 10, 1))
	m, _ := p.source().Manifest(context.Background())
	stale := p.source()
	cases := []struct {
		status int
		want   error
	}{{404, ErrNotFound}, {202, ErrPreparing}, {412, ErrETagChanged}}
	for _, c := range cases {
		p.set(func(p *fakePeer) { p.status = c.status })
		if _, err := stale.Range(context.Background(), m.Files[0], "e1", 0, 5); !errors.Is(err, wantRange(c.want)) {
			t.Errorf("range %d: %v", c.status, err)
		}
		if _, err := stale.Manifest(context.Background()); c.status != 412 && !errors.Is(err, c.want) {
			t.Errorf("manifest %d: %v", c.status, err)
		}
	}
	p.set(func(p *fakePeer) { p.status = 500 })
	if _, err := stale.Manifest(context.Background()); err == nil || errors.Is(err, ErrNotFound) {
		t.Fatalf("a 500 is a plain error, got %v", err)
	}
}

// a 202 on a ranged read means nothing; only 206 is a range answer
func wantRange(e error) error {
	if errors.Is(e, ErrPreparing) {
		return errUnexpectedStatus
	}
	return e
}

func TestHTTPSourceRejectsAnAnswerWithoutRangeSupport(t *testing.T) {
	p := newPeer(t, randomFile("a", 10, 1))
	m, _ := p.source().Manifest(context.Background())
	p.set(func(p *fakePeer) { p.status = 200 })
	if _, err := p.source().Range(context.Background(), m.Files[0], "e1", 0, 5); err == nil {
		t.Fatal("a 200 would hand over the whole file; it must be refused")
	}
}
