// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package profiles

import (
	"context"
	"errors"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
)

// The default profile of new series and movies: the config file's
// mediaKinds.<kind>.defaultProfile wins, then the owner's choice saved from
// the web UI, then the built-in default. A key that does not (or no longer)
// names a profile serving the kind is skipped.

// Prefs is the small settings store the choice lives in (store.Settings).
type Prefs interface {
	Get(ctx context.Context, key string) (string, bool, error)
	Set(ctx context.Context, key, value string) error
}

// defaultableKinds can have a chosen default profile.
var defaultableKinds = []domain.MediaKind{domain.KindTV, domain.KindMovie}

func prefKey(k domain.MediaKind) string { return "defaultProfile." + string(k) }

// ErrDefaultLocked refuses a change the config file decides.
var ErrDefaultLocked = errors.New("the default profile is set in the config file; change it there")

// DefaultKey is the profile a new item of kind gets when none is chosen.
func (s *Service) DefaultKey(ctx context.Context, k domain.MediaKind) string {
	if key := s.cfg().DefaultProfile(k); serves(key, k) {
		return key
	}
	if s.d.Prefs != nil {
		if key, ok, err := s.d.Prefs.Get(ctx, prefKey(k)); err == nil && ok && serves(key, k) {
			return key
		}
	}
	return defaultKeys[k]
}

func serves(key string, k domain.MediaKind) bool {
	if key == "" {
		return false
	}
	_, ok := decide.Lookup(k, key)
	return ok
}

// DefaultChoice is the default profile per video kind, with the config lock.
type DefaultChoice struct {
	TV      string          `json:"tv"`
	Movie   string          `json:"movie"`
	Managed *config.Managed `json:"managed,omitempty"`
}

// Defaults reports the default profile of each video kind.
func (s *Service) Defaults(ctx context.Context) DefaultChoice {
	d := DefaultChoice{TV: s.DefaultKey(ctx, domain.KindTV), Movie: s.DefaultKey(ctx, domain.KindMovie)}
	for _, k := range defaultableKinds {
		if m := s.cfg().ManagedBy("mediaKinds." + string(k) + ".defaultProfile"); m != nil {
			d.Managed = m
		}
	}
	return d
}

// checkDefaults refuses a kind the config file decides and keys that do
// not serve their kind.
func (s *Service) checkDefaults(set map[domain.MediaKind]*string) error {
	var errs []decide.DocError
	for _, k := range defaultableKinds {
		key := set[k]
		switch {
		case key == nil:
		case s.cfg().DefaultProfile(k) != "":
			return ErrDefaultLocked
		case *key != "" && !serves(*key, k):
			errs = append(errs, decide.DocError{Path: string(k), Msg: "no profile with this key serves " + string(k)})
		}
	}
	if len(errs) > 0 {
		return InvalidError{errs}
	}
	return nil
}

// DefaultRequest sets the default profile of some kinds; nil leaves a kind
// as it is, "" returns it to the built-in default.
type DefaultRequest struct {
	TV    *string `json:"tv"`
	Movie *string `json:"movie"`
}

// SetDefaults saves the owner's choice; every key must serve its kind.
func (s *Service) SetDefaults(ctx context.Context, req DefaultRequest) (DefaultChoice, error) {
	set := map[domain.MediaKind]*string{domain.KindTV: req.TV, domain.KindMovie: req.Movie}
	if err := s.checkDefaults(set); err != nil {
		return DefaultChoice{}, err
	}
	if s.d.Prefs == nil {
		return DefaultChoice{}, errors.New("no settings store")
	}
	for _, k := range defaultableKinds {
		if key := set[k]; key != nil {
			if err := s.d.Prefs.Set(ctx, prefKey(k), *key); err != nil {
				return DefaultChoice{}, err
			}
		}
	}
	return s.Defaults(ctx), nil
}
