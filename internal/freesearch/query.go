// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package freesearch

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/jrand0m/lootarr/internal/domain"
)

// Query bounds.
const (
	MaxText       = 200 // characters of search text
	MaxCategories = 20
)

// Query is one free search: text, and optionally a media kind, standard
// categories and the indexers to ask (none = every indexer).
type Query struct {
	Text       string
	Kind       domain.MediaKind
	Categories []int
	Indexers   []domain.ObjectKey
}

// FieldError is a query the server refuses, naming the parameter.
type FieldError struct {
	Field   string
	Message string
}

func (e *FieldError) Error() string { return e.Message }

// ParseQuery reads a free search from URL parameters q, kind, cats and
// indexers. known says whether an indexer key exists.
func ParseQuery(v url.Values, modes domain.Modes, known func(domain.ObjectKey) bool) (Query, error) {
	q := Query{Text: strings.TrimSpace(v.Get("q"))}
	if n := len([]rune(q.Text)); n == 0 || n > MaxText {
		return Query{}, &FieldError{"q", fmt.Sprintf("the search text must be 1 to %d characters", MaxText)}
	}
	var err error
	if q.Kind, err = parseKind(v.Get("kind"), modes); err != nil {
		return Query{}, err
	}
	if q.Categories, err = parseCategories(list(v["cats"])); err != nil {
		return Query{}, err
	}
	for _, k := range list(v["indexers"]) {
		if !known(domain.ObjectKey(k)) {
			return Query{}, &FieldError{"indexers", "there is no indexer " + strconv.Quote(k)}
		}
		q.Indexers = append(q.Indexers, domain.ObjectKey(k))
	}
	return q, nil
}

func parseKind(s string, modes domain.Modes) (domain.MediaKind, error) {
	if s == "" {
		return "", nil
	}
	k, err := domain.ParseMediaKind(s)
	if err != nil {
		return "", &FieldError{"kind", "kind must be movie, tv, music or book"}
	}
	if modes.Of(k) == domain.ModeDisabled {
		return "", &FieldError{"kind", "the " + s + " kind is disabled"}
	}
	return k, nil
}

func parseCategories(raw []string) ([]int, error) {
	if len(raw) > MaxCategories {
		return nil, &FieldError{"cats", fmt.Sprintf("at most %d categories", MaxCategories)}
	}
	var out []int
	for _, s := range raw {
		c, err := strconv.Atoi(s)
		if err != nil || c < 1000 || c > 8999 {
			return nil, &FieldError{"cats", "categories are standard category numbers from 1000 to 8999"}
		}
		out = append(out, c)
	}
	return out, nil
}

// list splits comma lists across repeated parameters, dropping blanks.
func list(vals []string) []string {
	var out []string
	for _, v := range vals {
		for _, s := range strings.Split(v, ",") {
			if s = strings.TrimSpace(s); s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}
