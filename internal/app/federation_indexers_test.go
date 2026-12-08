// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/definition"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation"
	"github.com/jrand0m/lootarr/internal/instances"
	"github.com/jrand0m/lootarr/internal/plugin"
)

func identitiesOver(running []instances.Running, defs ...*definition.Definition) fedIndexers {
	return fedIndexers{
		running: func() []instances.Running { return running },
		definition: func(id string) (*definition.Definition, bool) {
			for _, d := range defs {
				if d.ID == id {
					return d, true
				}
			}
			return nil, false
		},
	}
}

func identityOf(t *testing.T, x fedIndexers, key domain.ObjectKey) federation.IndexerIdentity {
	t.Helper()
	for _, id := range x.Identities() {
		if id.Key == key {
			return id
		}
	}
	t.Fatalf("no identity for %s in %+v", key, x.Identities())
	return federation.IndexerIdentity{}
}

func TestIndexerIdentityOfDefinitions(t *testing.T) {
	trackers := []string{"udp://tracker.example:1337/announce"}
	x := identitiesOver([]instances.Running{
		{Key: "tpb", PluginID: "thepiratebay", Settings: plugin.Settings{"cookie": "session=s3cret"}},
		{Key: "quiet", PluginID: "quietdef"},
		{Key: "club", PluginID: "clubdef"},
	},
		&definition.Definition{ID: "thepiratebay", Privacy: definition.Public, PrivacyDeclared: true, MagnetTrackers: trackers},
		&definition.Definition{ID: "quietdef", Privacy: definition.Public, MagnetTrackers: trackers},
		&definition.Definition{ID: "clubdef", Privacy: definition.Private, PrivacyDeclared: true})

	tpb := identityOf(t, x, "tpb")
	if tpb.Def != "thepiratebay" || !tpb.Public || !slices.Equal(tpb.Trackers, trackers) {
		t.Fatalf("declared public definition: %+v", tpb)
	}
	if q := identityOf(t, x, "quiet"); q.Def != "quietdef" || q.Public || q.Trackers != nil {
		t.Fatalf("undeclared privacy must count as private: %+v", q)
	}
	if c := identityOf(t, x, "club"); c.Def != "clubdef" || c.Public {
		t.Fatalf("private definition: %+v", c)
	}
	if got := x.Trackers("thepiratebay"); !slices.Equal(got, trackers) {
		t.Fatalf("trackers of a public definition: %v", got)
	}
	if got := x.Trackers("quietdef"); got != nil {
		t.Fatalf("an undeclared definition lists no magnet trackers: %v", got)
	}
	if got := x.Trackers("unknown"); got != nil {
		t.Fatalf("unknown definition: %v", got)
	}
}

func TestIndexerIdentityOfGenericPlugins(t *testing.T) {
	x := identitiesOver([]instances.Running{
		{Key: "jackett", PluginID: "torznab", Settings: plugin.Settings{
			"url": "https://User:pw@Jackett.Example.NET:9117/api/v2.0/indexers/club/results/torznab?apikey=k3y", "apiKey": "k3y"}},
		{Key: "broken", PluginID: "torznab", Settings: plugin.Settings{"url": "::not a url"}},
		{Key: "nourl", PluginID: "newznab"},
	})
	j := identityOf(t, x, "jackett")
	if j.Def != "torznab@jackett.example.net" || j.Public || j.Trackers != nil {
		t.Fatalf("generic plugin identity: %+v", j)
	}
	if len(x.Identities()) != 1 {
		t.Fatalf("instances without a usable address have no identity: %+v", x.Identities())
	}
	out, _ := json.Marshal(x.Identities())
	for _, secret := range []string{"k3y", "pw", "User", "9117", "/api", "club/results"} {
		if strings.Contains(string(out), secret) {
			t.Fatalf("identity carries %q: %s", secret, out)
		}
	}
}
