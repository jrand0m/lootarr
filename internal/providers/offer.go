// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package providers

import (
	"context"

	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// InstalledOffer is an installed provider that declares onboarding.
type InstalledOffer struct {
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	Onboarding *abi.Onboarding `json:"onboarding"`
	Schema     abi.Schema      `json:"schema"`
}

// CatalogueOffer is a provider the catalogue offers to install.
type CatalogueOffer struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Version     string          `json:"version"`
	Permissions abi.Permissions `json:"permissions"`
}

// OfferView is what onboarding shows: Show for the first-run offer (once),
// ShowOnEmpty for the empty Profiles page (always while there is something
// to offer).
type OfferView struct {
	Show        bool             `json:"show"`
	ShowOnEmpty bool             `json:"showOnEmpty"`
	Installed   []InstalledOffer `json:"installed"`
	Catalogue   []CatalogueOffer `json:"catalogue"`
}

// Offer decides the onboarding offer (pure): installed providers with
// onboarding are offered; catalogue providers only when installs from the
// web UI are allowed; the first-run offer only until it was shown once.
func Offer(installed []InstalledOffer, catalogue []CatalogueOffer, uiInstall, offered bool) OfferView {
	v := OfferView{Installed: []InstalledOffer{}, Catalogue: []CatalogueOffer{}}
	ids := map[string]bool{}
	for _, i := range installed {
		if i.Onboarding != nil {
			v.Installed = append(v.Installed, i)
		}
		ids[i.ID] = true
	}
	if uiInstall {
		for _, c := range catalogue {
			if !ids[c.ID] {
				v.Catalogue = append(v.Catalogue, c)
			}
		}
	}
	v.ShowOnEmpty = len(v.Installed) > 0 || len(v.Catalogue) > 0
	v.Show = v.ShowOnEmpty && !offered
	return v
}

// offeredKey records that the first-run offer was shown.
const offeredKey = "onboarding.providersOffered"

// Offer builds the onboarding offer from the installed providers, the
// catalogue and the install policy.
func (s *Service) Offer(ctx context.Context) OfferView {
	var installed []InstalledOffer
	for _, m := range s.d.Modules.Providers() {
		if !m.Active {
			continue
		}
		d, err := s.Describe(ctx, m.ID)
		if err != nil {
			s.d.Log.Warn("profile provider describe failed", "plugin", m.ID, "err", err)
			continue
		}
		installed = append(installed, InstalledOffer{ID: m.ID, Name: m.Name, Onboarding: d.Onboarding, Schema: m.Schema})
	}
	var cat []CatalogueOffer
	if s.d.Catalogue != nil {
		cat = s.d.Catalogue(ctx)
	}
	uiInstall := s.d.UIInstall != nil && s.d.UIInstall()
	offered := false
	if s.d.Prefs != nil {
		v, ok, err := s.d.Prefs.Get(ctx, offeredKey)
		offered = err == nil && ok && v == "true"
	}
	return Offer(installed, cat, uiInstall, offered)
}

// Dismiss records the first-run offer as shown.
func (s *Service) Dismiss(ctx context.Context) error {
	if s.d.Prefs == nil {
		return nil
	}
	return s.d.Prefs.Set(ctx, offeredKey, "true")
}
