// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package qbittorrent

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/jrand0m/lootarr/internal/plugin"
)

var _ plugin.Archiver = (*Client)(nil)

// maxExport caps an exported .torrent file.
const maxExport = 8 << 20

// ExportTorrent returns the torrent's .torrent file (qBittorrent 4.5+). The
// bytes must hash to the requested id. It answers nil while qBittorrent has
// no metadata yet (409) and ErrUnsupported when the client lacks the call.
func (c *Client) ExportTorrent(ctx context.Context, id string) ([]byte, error) {
	resp, err := c.get(ctx, "torrents/export", url.Values{"hash": {strings.ToLower(id)}}, maxExport)
	if err != nil {
		return nil, exportFailure(err)
	}
	hash, err := torrentHash(resp.Body)
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(hash, id) {
		return nil, plugin.Errorf(plugin.ClassParse, "qBittorrent exported the torrent %s instead of %s", hash, id)
	}
	return resp.Body, nil
}

// exportFailure reads the statuses with a meaning for an export: 409 is
// "no metadata yet" (no error), 404 and 405 a client without the call.
func exportFailure(err error) error {
	hs := new(httpStatus)
	if !errors.As(err, hs) {
		return err
	}
	switch hs.code {
	case http.StatusConflict:
		return nil
	case http.StatusNotFound, http.StatusMethodNotAllowed:
		return plugin.ErrUnsupported
	}
	return err
}
