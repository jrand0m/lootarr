// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package qbittorrent

import (
	"bytes"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/plugin"
)

// paddedTorrent is the fixture torrent grown to exactly size bytes with a
// padding key before the info dictionary, so its info hash stays the fixture's.
func paddedTorrent(t *testing.T, size int) []byte {
	t.Helper()
	rest := "4:info" + infoDict + "e"
	n := size - len("d1:a") - len(rest)
	for digits := 1; ; digits++ {
		body := n - digits - 1
		if len(strconv.Itoa(body)) == digits {
			b := []byte("d1:a" + strconv.Itoa(body) + ":" + strings.Repeat("x", body) + rest)
			if len(b) != size {
				t.Fatalf("padded torrent is %d bytes, want %d", len(b), size)
			}
			return b
		}
	}
}

func TestExportReturnsTheTorrentOfThatHash(t *testing.T) {
	f := newFake(t, "v5.0.1")
	hash := fixtureHash()
	f.put(hash, map[string]any{"name": "x", "state": "stalledUP", "export": torrentFile})
	c := newClient(t, f, nil)
	for _, id := range []string{hash, strings.ToUpper(hash)} {
		b, err := c.ExportTorrent(t.Context(), id)
		if err != nil || !bytes.Equal(b, torrentFile) {
			t.Errorf("%s: %q %v", id, b, err)
		}
	}
}

func TestExportRefusesBytesOfAnotherTorrent(t *testing.T) {
	f := newFake(t, "v5.0.1")
	f.put(magnetHex, map[string]any{"name": "x", "state": "stalledUP", "export": torrentFile})
	b, err := newClient(t, f, nil).ExportTorrent(t.Context(), magnetHex)
	if b != nil || plugin.ClassOf(err) != plugin.ClassParse || !strings.Contains(err.Error(), fixtureHash()) {
		t.Errorf("%q %v, want a parse error naming the other hash", b, err)
	}
}

func TestExportRefusesBytesThatAreNoTorrent(t *testing.T) {
	f := newFake(t, "v5.0.1")
	f.put(magnetHex, map[string]any{"name": "x", "state": "stalledUP", "export": []byte("<html>")})
	b, err := newClient(t, f, nil).ExportTorrent(t.Context(), magnetHex)
	if b != nil || plugin.ClassOf(err) != plugin.ClassParse {
		t.Errorf("%q %v, want a parse error", b, err)
	}
}

func TestExportSizeCapIsEightMiB(t *testing.T) {
	f := newFake(t, "v5.0.1")
	hash := fixtureHash()
	c := newClient(t, f, nil)
	limit := 8 << 20
	f.put(hash, map[string]any{"name": "x", "state": "stalledUP", "export": paddedTorrent(t, limit)})
	if b, err := c.ExportTorrent(t.Context(), hash); err != nil || len(b) != limit {
		t.Errorf("at the cap: %d bytes, %v", len(b), err)
	}
	f.put(hash, map[string]any{"name": "x", "state": "stalledUP", "export": paddedTorrent(t, limit+1)})
	if b, err := c.ExportTorrent(t.Context(), hash); b != nil || plugin.ClassOf(err) != plugin.ClassParse {
		t.Errorf("over the cap: %d bytes, %v", len(b), err)
	}
}

func TestExportWithoutMetadataAnswersNothing(t *testing.T) {
	f := newFake(t, "v5.0.1")
	f.put(magnetHex, map[string]any{"name": "x", "state": "metaDL", "has_metadata": false})
	b, err := newClient(t, f, nil).ExportTorrent(t.Context(), magnetHex)
	if b != nil || err != nil {
		t.Errorf("%q %v, want nil, nil", b, err)
	}
}

func TestExportOnAClientWithoutTheCallIsUnsupported(t *testing.T) {
	for _, code := range []int{http.StatusNotFound, http.StatusMethodNotAllowed} {
		f := newFake(t, "v4.4.5")
		f.exportCode = code
		b, err := newClient(t, f, nil).ExportTorrent(t.Context(), magnetHex)
		if b != nil || !errors.Is(err, plugin.ErrUnsupported) {
			t.Errorf("HTTP %d: %q %v, want ErrUnsupported", code, b, err)
		}
	}
}

func TestExportPassesOtherFailuresOn(t *testing.T) {
	cases := map[int]plugin.FailureClass{http.StatusBadRequest: plugin.ClassServerError, http.StatusInternalServerError: plugin.ClassServerError}
	for code, want := range cases {
		f := newFake(t, "v5.0.1")
		f.exportCode = code
		b, err := newClient(t, f, nil).ExportTorrent(t.Context(), magnetHex)
		if b != nil || plugin.ClassOf(err) != want || errors.Is(err, plugin.ErrUnsupported) {
			t.Errorf("HTTP %d: %q %v, want %s", code, b, err, want)
		}
	}
}

func TestQBittorrentIsAnArchiver(t *testing.T) {
	f := newFake(t, "v5.0.1")
	if _, ok := plugin.As[plugin.Archiver](any(newClient(t, f, nil))); !ok {
		t.Error("qBittorrent must offer the archive capability")
	}
	if !slices.Contains(manifest.Capabilities, "archive") {
		t.Errorf("manifest capabilities %v lack archive", manifest.Capabilities)
	}
}
