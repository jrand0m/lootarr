// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package lifecycle

import (
	"encoding/base32"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// Magnet is a parsed magnet link.
type Magnet struct {
	Hash     string // the v1 info hash, lower-case hex
	Name     string
	Trackers []string
}

var errMagnet = errors.New("not a magnet link with a v1 info hash")

const (
	magnetPrefix = "magnet:?"
	btihPrefix   = "urn:btih:"
)

// ParseMagnet reads a magnet link's v1 info hash (hex or base32), display
// name and trackers.
func ParseMagnet(raw string) (Magnet, error) {
	if !hasPrefixFold(raw, magnetPrefix) {
		return Magnet{}, errMagnet
	}
	q, err := url.ParseQuery(raw[len(magnetPrefix):])
	if err != nil {
		return Magnet{}, fmt.Errorf("magnet: %w", err)
	}
	for _, xt := range q["xt"] {
		if hash, ok := btih(xt); ok {
			return Magnet{Hash: hash, Name: q.Get("dn"), Trackers: q["tr"]}, nil
		}
	}
	return Magnet{}, errMagnet
}

func hasPrefixFold(s, prefix string) bool {
	return strings.EqualFold(s[:min(len(s), len(prefix))], prefix)
}

// btih reads the info hash of an exact topic in either of its encodings.
func btih(xt string) (string, bool) {
	if !hasPrefixFold(xt, btihPrefix) {
		return "", false
	}
	h := xt[len(btihPrefix):]
	switch len(h) {
	case hex.EncodedLen(20):
		b, err := hex.DecodeString(h)
		return hex.EncodeToString(b), err == nil
	case base32.StdEncoding.EncodedLen(20):
		b, err := base32.StdEncoding.DecodeString(strings.ToUpper(h))
		return hex.EncodeToString(b), err == nil
	}
	return "", false
}

// Origins reduces tracker URLs to scheme://host[:port], dropping any passkey
// in the user info, path or query. Unparsable or host-less trackers are
// skipped and duplicates removed; the order is kept.
func Origins(trackers []string) []string {
	out := newUniq()
	for _, tr := range trackers {
		u, err := url.Parse(tr)
		if err != nil || u.Scheme == "" || u.Host == "" {
			continue
		}
		out.add(u.Scheme + "://" + strings.ToLower(u.Host))
	}
	return out.list
}

// uniq collects non-empty strings once each, in the order first seen.
type uniq struct {
	seen map[string]bool
	list []string
}

func newUniq() *uniq { return &uniq{seen: map[string]bool{}, list: []string{}} }

func (u *uniq) add(s string) {
	if s == "" || u.seen[s] {
		return
	}
	u.seen[s] = true
	u.list = append(u.list, s)
}
