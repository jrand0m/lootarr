package app

import (
	"errors"
	"io"

	"github.com/jrand0m/corsarr/internal/modules"
	"github.com/jrand0m/corsarr/internal/plugin"
	"github.com/jrand0m/corsarr/internal/providers"
	"github.com/jrand0m/corsarr/sdk/go/abi"
)

// providerModules adapts the module store and the plugin registry to the
// provider service: installed modules of kind profiles, and a running
// instance of one built by the registry (so updates hot-swap it).
type providerModules struct{ a *App }

func (m providerModules) Providers() []providers.Module {
	if m.a.d.Modules == nil {
		return nil
	}
	var out []providers.Module
	for _, info := range m.a.d.Modules.List() {
		if info.Kind != abi.KindProfiles {
			continue
		}
		out = append(out, providers.Module{ID: info.ID, Name: orID(info.Manifest.Name, info.ID), Version: info.Version,
			Schema: info.Manifest.Settings, Active: info.Status == modules.StatusActive})
	}
	return out
}

func orID(name, id string) string {
	if name == "" {
		return id
	}
	return name
}

var errNotProvider = errors.New("not a profile-provider plugin")

func (m providerModules) Open(id string) (plugin.ProfileProvider, func(), error) {
	reg, ok := m.a.d.Plugins.Get(id)
	if !ok || reg.Manifest.Kind != plugin.KindProfiles {
		return nil, nil, errNotProvider
	}
	inst, err := reg.New(plugin.Instance{Key: "provider", PluginID: id})
	if err != nil {
		return nil, nil, err
	}
	p, ok := inst.(plugin.ProfileProvider)
	if !ok {
		return nil, nil, errNotProvider
	}
	closeFn := func() {}
	if c, ok := inst.(io.Closer); ok {
		closeFn = func() { _ = c.Close() }
	}
	return p, closeFn, nil
}

// moduleName names a module for the managed lock.
func (a *App) moduleName(id string) string {
	if a.d.Modules == nil {
		return id
	}
	if info, ok := a.d.Modules.Get(id); ok {
		return orID(info.Manifest.Name, id)
	}
	return id
}

// newProviders builds the profile-provider service.
func (a *App) newProviders() {
	a.Providers = providers.New(providers.Deps{Modules: providerModules{a}, Profiles: a.Profiles, Repo: a.d.Store.Providers(),
		Config: a.d.Config, Log: a.d.Log})
}
