// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package books

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
)

// DefaultMetadataProfile is the metadata profile an author gets when none
// is chosen.
const DefaultMetadataProfile = "standard"

// ProfileChoice is a quality profile offered for one format.
type ProfileChoice struct {
	Key       string `json:"key"`
	Name      string `json:"name"`
	Cutoff    string `json:"cutoff"`
	IsDefault bool   `json:"isDefault"`
}

// Choices lists the quality profiles of each format, the metadata profiles
// and the defaults the add form starts from.
type Choices struct {
	Ebook     []ProfileChoice              `json:"ebook"`
	Audiobook []ProfileChoice              `json:"audiobook"`
	Metadata  []domain.BookMetadataProfile `json:"metadata"`
	Defaults  map[string]string            `json:"defaults"`
}

// Profiles answers the profile choices.
func (s *Service) Profiles(ctx context.Context) (Choices, error) {
	c := Choices{Ebook: []ProfileChoice{}, Audiobook: []ProfileChoice{}, Defaults: map[string]string{
		"ebook": string(domain.FormatEbook), "audiobook": string(domain.FormatAudiobook), "metadata": DefaultMetadataProfile}}
	for _, p := range decide.ProfilesFor(domain.KindBook) {
		ch := ProfileChoice{Key: p.Key(), Name: p.Spec().Name, Cutoff: string(p.Spec().Cutoff)}
		switch decide.FamilyOf(p.Spec().Cutoff) {
		case decide.FamilyEbook:
			ch.IsDefault = ch.Key == c.Defaults["ebook"]
			c.Ebook = append(c.Ebook, ch)
		case decide.FamilyAudiobook:
			ch.IsDefault = ch.Key == c.Defaults["audiobook"]
			c.Audiobook = append(c.Audiobook, ch)
		}
	}
	var err error
	c.Metadata, err = s.d.Repo.MetadataProfiles(ctx)
	return c, err
}

// MetadataProfileView is a metadata profile with the number of authors
// using it.
type MetadataProfileView struct {
	domain.BookMetadataProfile
	InUse int `json:"inUse"`
}

// MetadataProfiles lists the metadata profiles with their use.
func (s *Service) MetadataProfiles(ctx context.Context) ([]MetadataProfileView, error) {
	ps, err := s.d.Repo.MetadataProfiles(ctx)
	out := make([]MetadataProfileView, 0, len(ps))
	for _, p := range ps {
		n, uerr := s.d.Repo.ProfileUse(ctx, p.Key)
		err = errors.Join(err, uerr)
		out = append(out, MetadataProfileView{BookMetadataProfile: p, InUse: n})
	}
	return out, err
}

var (
	langCode = regexp.MustCompile(`^[a-z]{3}$`)
	keyClean = regexp.MustCompile(`[^a-z0-9]+`)
)

// ParseMetadataProfile checks a metadata profile: a name, a key (from the
// name when empty), pages at least zero and three-letter language codes.
func ParseMetadataProfile(p domain.BookMetadataProfile) (domain.BookMetadataProfile, error) {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return p, FieldError{Field: "name", Msg: "a name is required"}
	}
	if p.Key == "" {
		p.Key = strings.Trim(keyClean.ReplaceAllString(strings.ToLower(p.Name), "-"), "-")
	}
	if p.Key == "" {
		return p, FieldError{Field: "key", Msg: "a key of letters and digits is required"}
	}
	if p.MinPages < 0 {
		return p, FieldError{Field: "minPages", Msg: "pages cannot be negative"}
	}
	for i, l := range p.Languages {
		if p.Languages[i] = strings.ToLower(strings.TrimSpace(l)); !langCode.MatchString(p.Languages[i]) {
			return p, FieldError{Field: "languages", Msg: l + " is not a three-letter language code such as eng"}
		}
	}
	if p.Languages == nil {
		p.Languages = []string{}
	}
	p.Builtin = false
	return p, nil
}

// PutMetadataProfile creates or updates a custom metadata profile; the
// built-in ones answer a conflict.
func (s *Service) PutMetadataProfile(ctx context.Context, p domain.BookMetadataProfile) (domain.BookMetadataProfile, error) {
	p, err := ParseMetadataProfile(p)
	if err != nil {
		return p, err
	}
	return p, conflict(s.d.Repo.PutMetadataProfile(ctx, p))
}

// DeleteMetadataProfile removes a custom metadata profile no author uses.
func (s *Service) DeleteMetadataProfile(ctx context.Context, key string) error {
	if _, err := found(s.d.Repo.MetadataProfile(ctx, key)); err != nil {
		return err
	}
	return conflict(s.d.Repo.DeleteMetadataProfile(ctx, key))
}

// MetadataProfileSchema is the form of a metadata profile.
func MetadataProfileSchema() []plugin.Field {
	zero := 0.0
	return []plugin.Field{
		{Key: "name", Type: plugin.FieldText, Label: "Name", Required: true},
		{Key: "minPages", Type: plugin.FieldNumber, Label: "Minimum pages", Help: "Works with fewer known pages are left unmonitored; 0 allows any length.",
			Default: 0, Min: &zero},
		{Key: "languages", Type: plugin.FieldList, Label: "Languages", Help: "Three-letter codes such as eng; empty allows every language."},
		{Key: "excludeCollections", Type: plugin.FieldBool, Label: "Leave collections unmonitored",
			Help: "Omnibus editions, box sets and anthologies stay unmonitored.", Default: true},
	}
}

// conflict reports the store's refusals as a conflict error.
func conflict(err error) error {
	var use store.InUseError
	switch {
	case errors.Is(err, store.ErrBuiltin):
		return ConflictError{"built-in metadata profiles cannot change"}
	case errors.As(err, &use):
		return ConflictError{use.Error()}
	}
	return err
}
