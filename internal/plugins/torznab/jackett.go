// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package torznab

import (
	"net/url"
	"regexp"
)

// jackettAllPath is Jackett's combined endpoint, which searches every
// indexer it has at once.
var jackettAllPath = regexp.MustCompile(`(?i)/api/v2\.0/indexers/all(/|$)`)

// jackettAll warns when an address points at Jackett's combined "all"
// endpoint: its capabilities describe none of the indexers behind it, its
// results mix them, and one failing indexer cannot be told from the rest.
func jackettAll(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || !jackettAllPath.MatchString(u.Path) {
		return ""
	}
	return "this is Jackett's combined \"all\" endpoint; its capabilities describe none of the indexers behind it and its results mix them. Add each Jackett indexer on its own with its /indexers/<id>/results/torznab address."
}
