// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package config

import (
	"errors"
	"net/url"
	"strings"
)

// MigrationSourceTypes are the apps a configured migration source may be.
var MigrationSourceTypes = []string{"sonarr", "radarr", "lidarr", "prowlarr"}

// MigrationSource is one migration.sources entry: an existing installation
// the migration reads, with its API key kept as a secret.
type MigrationSource struct {
	Name   string
	Type   string
	URL    string
	APIKey Secret
}

func migrationNode() *Node {
	return obj("Existing installations the migration reads from, so the web flow and lootarr migrate --source=<name> never ask for an API key.",
		Field{Name: "sources", Node: &Node{Kind: KindMap,
			Doc: "One entry per installation, keyed by a name you choose (lower-case letters and digits).",
			Elem: obj("",
				Field{Name: "type", Node: &Node{Kind: KindEnum, Required: true, Enum: MigrationSourceTypes,
					Doc: "Which app this installation is."}},
				Field{Name: "url", Node: &Node{Kind: KindString, Required: true, Check: checkHTTPURL,
					Doc: "Base address of the installation as lootarr reaches it, for example http://sonarr:8989."}},
				Field{Name: "apiKey", Node: &Node{Kind: KindSecret, Required: true,
					Doc: "The installation's API key, shown in its own settings; a reference keeps it out of the file. lootarr only reads with it and never shows it."}},
			)}})
}

// checkHTTPURL accepts an http or https address with a host; the message
// never repeats the value, which may carry credentials.
func checkHTTPURL(s string) error {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("must be an http or https address with a host, e.g. http://sonarr:8989")
	}
	return nil
}

func migrationSourcesOf(t tree) map[string]MigrationSource {
	out := map[string]MigrationSource{}
	section, _ := t["migration"].(tree)
	sources, _ := section["sources"].(tree)
	for name, v := range sources {
		f, _ := v.(tree)
		s := MigrationSource{Name: name}
		s.Type, _ = f["type"].(string)
		s.URL, _ = f["url"].(string)
		s.APIKey, _ = f["apiKey"].(Secret)
		out[name] = s
	}
	return out
}
