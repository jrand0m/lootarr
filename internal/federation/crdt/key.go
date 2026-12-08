// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package crdt

import (
	"fmt"
	"regexp"

	"github.com/jrand0m/lootarr/internal/domain"
)

// ItemKey names a replicated item by its media kind and a global provider
// id: movie:tmdb:<id>, tv:tmdb:<id>, music:mb:<artist id>. Only ParseItemKey
// and KeyFor build one, so a non-zero key is always well formed.
type ItemKey struct {
	kind   domain.MediaKind
	scheme string
	id     string
}

// keyForm is the scheme and id grammar of each replicated kind.
type keyForm struct {
	scheme string
	id     *regexp.Regexp
}

var (
	tmdbID = regexp.MustCompile(`^[1-9][0-9]{0,9}$`)
	mbID   = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

	keyForms = map[domain.MediaKind]keyForm{
		domain.KindMovie: {"tmdb", tmdbID},
		domain.KindTV:    {"tmdb", tmdbID},
		domain.KindMusic: {"mb", mbID},
	}

	keyPattern = regexp.MustCompile(`^([a-z]+):([a-z]+):([^:]+)$`)
)

// ParseItemKey reads the text form of a key; any other form is an error.
func ParseItemKey(s string) (ItemKey, error) {
	m := keyPattern.FindStringSubmatch(s)
	if m == nil {
		return ItemKey{}, fmt.Errorf("malformed item key %q", s)
	}
	k, err := KeyFor(domain.MediaKind(m[1]), m[3])
	if err != nil || k.scheme != m[2] {
		return ItemKey{}, fmt.Errorf("malformed item key %q", s)
	}
	return k, nil
}

// KeyFor builds the key of an item of kind with its provider id.
func KeyFor(kind domain.MediaKind, id string) (ItemKey, error) {
	f, ok := keyForms[kind]
	if !ok {
		return ItemKey{}, fmt.Errorf("media kind %q is not replicated", kind)
	}
	if !f.id.MatchString(id) {
		return ItemKey{}, fmt.Errorf("malformed %s id %q", kind, id)
	}
	return ItemKey{kind: kind, scheme: f.scheme, id: id}, nil
}

// Kind is the item's media kind.
func (k ItemKey) Kind() domain.MediaKind { return k.kind }

// Scheme names the provider of the id (tmdb, mb).
func (k ItemKey) Scheme() string { return k.scheme }

// ID is the provider id.
func (k ItemKey) ID() string { return k.id }

// IsZero reports whether k was never set.
func (k ItemKey) IsZero() bool { return k == ItemKey{} }

func (k ItemKey) String() string { return string(k.kind) + ":" + k.scheme + ":" + k.id }

// MarshalText writes the text form, so a key is a JSON string.
func (k ItemKey) MarshalText() ([]byte, error) { return []byte(k.String()), nil }

// UnmarshalText parses the text form.
func (k *ItemKey) UnmarshalText(b []byte) error {
	v, err := ParseItemKey(string(b))
	*k = v
	return err
}
