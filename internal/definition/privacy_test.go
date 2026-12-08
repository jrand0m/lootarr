// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package definition

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestPrivacyDeclared(t *testing.T) {
	for name, tc := range map[string]struct {
		extra    string
		declared bool
		privacy  Privacy
	}{
		"declared public":  {"privacy: public\n", true, Public},
		"declared private": {"privacy: private\n", true, Private},
		"undeclared":       {"", false, Public},
	} {
		t.Run(name, func(t *testing.T) {
			d := mustParse(t, tc.extra+jsonDef)
			if d.PrivacyDeclared != tc.declared || d.Privacy != tc.privacy {
				t.Fatalf("declared %v privacy %q", d.PrivacyDeclared, d.Privacy)
			}
		})
	}
}

func TestPrivacyDeclaredStaysOutOfJSON(t *testing.T) {
	b, _ := json.Marshal(Definition{PrivacyDeclared: true})
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	for k := range m {
		if k == "PrivacyDeclared" || k == "privacyDeclared" {
			t.Fatalf("leaked: %s", b)
		}
	}
}

func TestPrivateDefinitionsNeverSynthesiseMagnets(t *testing.T) {
	base, _ := url.Parse("https://site.test/")
	now := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	hash := "0123456789abcdef0123456789abcdef01234567"
	for name, tc := range map[string]struct {
		privacy    string
		row        Row
		wantMagnet bool
		wantOK     bool
		wantURL    string
	}{
		"public, hash only":         {"public", Row{"title": "T", "infohash": hash}, true, true, "magnet:"},
		"private, hash only":        {"private", Row{"title": "T", "infohash": hash}, false, false, ""},
		"semi-private, hash only":   {"semi-private", Row{"title": "T", "infohash": hash}, false, false, ""},
		"private, hash and file":    {"private", Row{"title": "T", "infohash": hash, "download": "/dl/1.torrent"}, false, true, "https://site.test/dl/1.torrent"},
		"private, site magnet kept": {"private", Row{"title": "T", "magnet": "magnet:?xt=urn:btih:" + hash + "&tr=x"}, true, true, "magnet:"},
	} {
		t.Run(name, func(t *testing.T) {
			d := mustParse(t, "privacy: "+tc.privacy+"\n"+jsonDef)
			rel, link, ok := d.Release(tc.row, base, now)
			if ok != tc.wantOK || (link.Magnet != "") != tc.wantMagnet || !strings.HasPrefix(rel.DownloadURL, tc.wantURL) {
				t.Fatalf("ok %v magnet %q download %q", ok, link.Magnet, rel.DownloadURL)
			}
			if ok && rel.InfoHash != hash {
				t.Errorf("hash %q", rel.InfoHash)
			}
		})
	}
}
