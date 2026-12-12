// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"context"
	"strings"
	"testing"
)

func TestTheAssistantToolsReachTheTorrentArchive(t *testing.T) {
	f := startFedApp(t, federationConfig(t.TempDir(), false))
	res, err := f.a.MCP.Invoke(context.Background(), "chatbot:phone", "list_torrent_archive", nil)
	if err != nil || res.Text != "0 torrents" {
		t.Fatalf("list = %+v %v", res, err)
	}
	if _, err := f.a.MCP.Invoke(context.Background(), "chatbot:phone", "get_torrent", []byte(`{"id":99}`)); err == nil ||
		!strings.HasPrefix(err.Error(), "not_found: ") {
		t.Fatalf("get = %v", err)
	}
}
