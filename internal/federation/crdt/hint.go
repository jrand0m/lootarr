// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package crdt

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jrand0m/lootarr/internal/domain"
)

// Hint tells other nodes which release a node imported for a unit of an
// item. It never carries a download URL, a credential or a file body: the
// guid travels only as its SHA-256, and a magnet only for a public torrent,
// built from the info hash, the title and the definition's public trackers.
type Hint struct {
	Title      string          `json:"title"`
	Protocol   domain.Protocol `json:"protocol"`
	Size       int64           `json:"size"`
	Quality    string          `json:"quality"`
	InfoHash   string          `json:"infoHash,omitempty"`
	GUIDHash   string          `json:"guidHash,omitempty"`
	IndexerDef string          `json:"indexerDef"`
	Public     bool            `json:"public,omitempty"`
	Magnet     string          `json:"magnet,omitempty"`
}

// HintKey is where a hint lives in an item: the unit ("" for a movie, S01E02
// or S01 for an episode or season pack, the release-group id for an album)
// and the quality id. The latest hint per key wins.
type HintKey struct {
	Unit    string
	Quality string
}

// Trackers returns the public trackers a magnet of an indexer definition may
// list; nil allows none.
type Trackers func(indexerDef string) []string

const maxTitle = 300

var (
	qualityPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{0,31}$`)
	unitPattern    = regexp.MustCompile(`^(|S[0-9]{2,4}(E[0-9]{2,4})?|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$`)
	indexerPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{0,63}(@[a-z0-9][a-z0-9.-]{0,252})?$`)
	infoHashForm   = regexp.MustCompile(`^(|[0-9a-f]{40}|[A-Z2-7]{32})$`)
	guidHashForm   = regexp.MustCompile(`^(|[0-9a-f]{64})$`)
	// unsafeText finds URLs, credentials and file bodies in free text.
	unsafeText = regexp.MustCompile(`(?i)(://|magnet:|(pass|api|auth)_?key\s*=|torrent_?pass\s*=|cookie\s*=|token\s*=|d[0-9]+:announce|<\?xml|<nzb|[\x00-\x1f\x7f])`)
)

// ParseHintKey checks a unit and a quality id.
func ParseHintKey(unit, quality string) (HintKey, error) {
	if !unitPattern.MatchString(unit) || !qualityPattern.MatchString(quality) {
		return HintKey{}, fmt.Errorf("malformed hint key %q/%q", unit, quality)
	}
	return HintKey{Unit: unit, Quality: quality}, nil
}

// HashGUID is the form in which a release guid travels: hex SHA-256 (guids
// are often detail URLs that carry a passkey).
func HashGUID(guid string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(guid))) }

// NormalInfoHash returns a BitTorrent info hash in its normal form: 40 lower
// hex digits, or 32 upper base32 letters.
func NormalInfoHash(s string) (string, bool) {
	for _, n := range []string{strings.ToLower(s), strings.ToUpper(s)} {
		if n != "" && infoHashForm.MatchString(n) {
			return n, true
		}
	}
	return "", false
}

// BuildMagnet writes the only magnet form a hint may carry.
func BuildMagnet(infoHash, title string, trackers []string) (string, error) {
	h, ok := NormalInfoHash(infoHash)
	if !ok {
		return "", fmt.Errorf("malformed info hash %q", infoHash)
	}
	var b strings.Builder
	b.WriteString("magnet:?xt=urn:btih:" + h + "&dn=" + url.QueryEscape(title))
	for _, tr := range trackers {
		b.WriteString("&tr=" + url.QueryEscape(tr))
	}
	return b.String(), nil
}

// ParseHint reads a hint received from a peer and rejects it unless every
// field is in its strict form.
func ParseHint(raw json.RawMessage, trackers Trackers) (Hint, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var h Hint
	if err := dec.Decode(&h); err != nil {
		return Hint{}, fmt.Errorf("malformed hint: %w", err)
	}
	if err := h.Check(trackers); err != nil {
		return Hint{}, err
	}
	return h, nil
}

// Check reports the first field that is not in its strict form.
func (h Hint) Check(trackers Trackers) error {
	for _, check := range []func() error{h.checkTitle, h.checkIDs, func() error { return h.checkMagnet(trackers) }} {
		if err := check(); err != nil {
			return err
		}
	}
	return nil
}

func (h Hint) checkTitle() error {
	n := utf8.RuneCountInString(h.Title)
	if n == 0 || n > maxTitle || unsafeText.MatchString(h.Title) {
		return errors.New("hint title is empty, too long or carries a link or credential")
	}
	return nil
}

func (h Hint) checkIDs() error {
	if h.Protocol != domain.ProtoTorrent && h.Protocol != domain.ProtoUsenet || h.Size < 0 {
		return fmt.Errorf("hint protocol %q or size %d not allowed", h.Protocol, h.Size)
	}
	for _, f := range []struct {
		name, value string
		form        *regexp.Regexp
	}{
		{"quality", h.Quality, qualityPattern},
		{"indexer definition", h.IndexerDef, indexerPattern},
		{"info hash", h.InfoHash, infoHashForm},
		{"guid hash", h.GUIDHash, guidHashForm},
	} {
		if !f.form.MatchString(f.value) {
			return fmt.Errorf("malformed hint %s %q", f.name, f.value)
		}
	}
	return nil
}

// checkMagnet accepts no magnet, or exactly the magnet BuildMagnet writes for
// this public torrent with trackers listed for its definition.
func (h Hint) checkMagnet(trackers Trackers) error {
	if h.Magnet == "" {
		return nil
	}
	if !h.Public || h.Protocol != domain.ProtoTorrent || h.InfoHash == "" {
		return errors.New("a magnet is allowed only for a public torrent with an info hash")
	}
	q, _ := url.ParseQuery(strings.TrimPrefix(h.Magnet, "magnet:?"))
	for _, tr := range q["tr"] {
		if trackers == nil || !slices.Contains(trackers(h.IndexerDef), tr) {
			return fmt.Errorf("magnet tracker %q is not a listed public tracker", tr)
		}
	}
	if want, _ := BuildMagnet(h.InfoHash, h.Title, q["tr"]); h.Magnet != want {
		return errors.New("magnet is not in the strict form")
	}
	return nil
}
