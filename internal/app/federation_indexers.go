// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"net/url"
	"strings"

	"github.com/jrand0m/lootarr/internal/definition"
	"github.com/jrand0m/lootarr/internal/federation"
	"github.com/jrand0m/lootarr/internal/instances"
)

// fedIndexers names the running indexers the way download hints do: a
// definition by its id, a generic plugin by its id and the host it talks to.
// Nothing else of an instance's settings leaves through it. Only a
// definition that declares itself public counts as public.
type fedIndexers struct {
	running    func() []instances.Running
	definition func(id string) (*definition.Definition, bool)
}

// Identities lists the running indexers that have an identity.
func (x fedIndexers) Identities() []federation.IndexerIdentity {
	var out []federation.IndexerIdentity
	for _, r := range x.running() {
		if id, ok := x.identity(r); ok {
			out = append(out, id)
		}
	}
	return out
}

func (x fedIndexers) identity(r instances.Running) (federation.IndexerIdentity, bool) {
	if d, ok := x.definition(r.PluginID); ok {
		return federation.IndexerIdentity{Key: r.Key, Def: d.ID, Public: declaredPublic(d), Trackers: x.Trackers(d.ID)}, true
	}
	u, err := url.Parse(r.Settings.String("url"))
	if err != nil || u.Hostname() == "" {
		return federation.IndexerIdentity{}, false
	}
	return federation.IndexerIdentity{Key: r.Key, Def: r.PluginID + "@" + strings.ToLower(u.Hostname())}, true
}

// Trackers are the magnet trackers of a declared-public definition.
func (x fedIndexers) Trackers(def string) []string {
	if d, ok := x.definition(def); ok && declaredPublic(d) {
		return d.MagnetTrackers
	}
	return nil
}

func declaredPublic(d *definition.Definition) bool {
	return d.PrivacyDeclared && d.Privacy == definition.Public
}
