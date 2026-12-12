// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package main

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/lifecycle"
	"github.com/jrand0m/lootarr/internal/store"
)

// records fills a data dir with one movie and n torrent records and reads
// the records back through the store.
func records(t *testing.T, n int, metadata bool) (*store.Store, []store.TorrentRecord) {
	t.Helper()
	dir := t.TempDir()
	if err := fill(dir, 1, false); err != nil {
		t.Fatal(err)
	}
	if err := addTorrents(dir, n, metadata); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	recs, err := st.Torrents().ByClient(context.Background(), fixtureClient)
	if err != nil || len(recs) != n {
		t.Fatalf("records: %d, %v", len(recs), err)
	}
	return st, recs
}

func TestTorrentRecordsCarryMagnetFilesVerdictAndMetadata(t *testing.T) {
	st, recs := records(t, 10, true)
	private := 0
	for _, r := range recs {
		if !strings.HasPrefix(r.Magnet, "magnet:?xt=urn:btih:"+r.InfoHash+"&dn=") || len(r.Trackers) != 4 {
			t.Fatalf("magnet and trackers: %q %v", r.Magnet, r.Trackers)
		}
		if len(r.Files) != 4 || r.Verdict != lifecycle.VerdictInLibrary || len(r.VerdictFiles) != 4 || r.Metadata != store.MetaStored {
			t.Fatalf("files, verdict and metadata: %+v", r)
		}
		b, ok, err := st.Torrents().Metadata(context.Background(), r.ID)
		if err != nil || !ok || len(b) > metadataSize || len(b) <= metadataSize-20 {
			t.Fatalf("metadata of %s: %d bytes, %v %v", r.Name, len(b), ok, err)
		}
		m, err := lifecycle.ParseMetainfo(b)
		if err != nil || m.Name != r.Name || !reflect.DeepEqual(m.Files, r.Files) || len(m.Trackers) != 4 {
			t.Fatalf("the metadata is a .torrent of the record: %+v %v", m, err)
		}
		if r.Private {
			private++
		}
	}
	if private != 1 {
		t.Fatalf("one in ten records is private: %d", private)
	}
}

func TestTorrentRecordsWithoutMetadata(t *testing.T) {
	st, recs := records(t, 3, false)
	for _, r := range recs {
		if _, ok, err := st.Torrents().Metadata(context.Background(), r.ID); ok || err != nil || r.Metadata != store.MetaNone {
			t.Fatalf("no metadata: %s %v %v", r.Metadata, ok, err)
		}
	}
}
