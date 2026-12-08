// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package mcp

import (
	"context"
	"fmt"
	"slices"
)

// ProfileProviders lists the installed profile-provider plugins and their
// state (read-only).
type ProfileProviders interface {
	ProviderList(ctx context.Context) ([]ProviderInfo, error)
}

// ProviderInfo is one profile provider as list_profile_providers shows it.
type ProviderInfo struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Version        string `json:"version"`
	DataVersion    string `json:"dataVersion,omitempty"`
	SettingsOrigin string `json:"settingsOrigin"` // db | config
	State          string `json:"state"`          // ok | changesWaiting | error
	Error          string `json:"error,omitempty"`
	Waiting        int    `json:"waiting"`
	Formats        int    `json:"formats"`
	Profiles       int    `json:"profiles"`
}

// ProvidersOut is list_profile_providers.
type ProvidersOut struct {
	Providers []ProviderInfo `json:"providers"`
}

// providerTools is list_profile_providers when a provider source is wired.
func (s *Service) providerTools() []Tool {
	tool := Tool{Name: "list_profile_providers", Title: "List profile providers",
		Description: "Installed profile-provider plugins with version, data version, where their settings come from, state (ok, changes waiting, error), how many changes wait and how many formats and profiles each maintains. Read-only.",
		Input:       object(map[string]schema{}), Run: bind(s.listProviders)}
	return slices.DeleteFunc([]Tool{tool}, func(Tool) bool { return s.d.ProfileProviders == nil })
}

func (s *Service) listProviders(ctx context.Context, _ struct{}) (Result, error) {
	list, err := s.d.ProfileProviders.ProviderList(ctx)
	if err != nil {
		return Result{}, err
	}
	if list == nil {
		list = []ProviderInfo{}
	}
	return Result{Text: fmt.Sprintf("%d profile providers", len(list)), Data: ProvidersOut{Providers: list}}, nil
}
