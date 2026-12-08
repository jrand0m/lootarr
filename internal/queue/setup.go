// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package queue

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

// SetupHealthType is the health record type of a download client's settings
// check, one record per client keyed like the client.
const SetupHealthType = "downloaderSetup"

// SetupRef is the health record of one client's settings check.
func SetupRef(key domain.ObjectKey) domain.IntegrationRef {
	return domain.IntegrationRef{Type: SetupHealthType, Key: key}
}

// SetupWarnings explains the client settings that put lootarr's downloads at
// risk: the client removing finished downloads at a share limit (possibly
// before they are imported), and a save folder inside a library root folder
// (unfinished downloads then show up in library scans and imports move files
// within the library). Paths are in lootarr's view.
func SetupWarnings(client string, cs plugin.ClientSetup, roots []string) []string {
	var out []string
	if cs.RemovesAtLimit != "" {
		out = append(out, fmt.Sprintf("%s removes finished torrents when they reach %s, which can delete a download before it is imported; set the action at the share limit to stop the torrent", client, cs.RemovesAtLimit))
	}
	for _, p := range cs.SavePaths {
		if root, ok := rootHolding(p, roots); ok {
			out = append(out, fmt.Sprintf("%s saves downloads to %s, inside the root folder %s; save downloads in a folder outside every root folder", client, p, root))
		}
	}
	return out
}

// rootHolding returns the root folder that is p or holds it.
func rootHolding(p string, roots []string) (string, bool) {
	p = filepath.Clean(p)
	for _, r := range roots {
		r = filepath.Clean(r)
		if p == r || strings.HasPrefix(p, strings.TrimSuffix(r, string(filepath.Separator))+string(filepath.Separator)) {
			return r, true
		}
	}
	return "", false
}

// Start readies the queue: downloads recorded before handles existed get
// theirs, then polling takes the cadence of the current load.
func (s *Service) Start(ctx context.Context) error {
	_, err := s.d.Repo.AssignHandles(ctx)
	s.Adjust(ctx)
	return err
}
