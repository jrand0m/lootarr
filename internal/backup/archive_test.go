// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package backup

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/store"
)

var testKey = bytes.Repeat([]byte{9}, store.KeySize)

// realDB writes a migrated database copy and returns its path.
func realDB(t *testing.T) string {
	t.Helper()
	st, err := store.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.Settings().Set(context.Background(), "k", "v")
	p := filepath.Join(t.TempDir(), "copy.db")
	if err := st.Snapshot(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	return p
}

func manifest() Manifest {
	return Manifest{Format: 1, Kind: Manual, CreatedAt: at, LootarrVersion: "0.17.0", SchemaVersion: 430, RequestedBy: ByUser}
}

func members(t *testing.T, path string) []string {
	t.Helper()
	f, _ := os.Open(path)
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	var out []string
	for {
		h, err := tr.Next()
		if err != nil {
			return out
		}
		out = append(out, h.Name)
	}
}

func TestWriteThenExtract(t *testing.T) {
	db := realDB(t)
	dst := filepath.Join(t.TempDir(), "a.tar.gz")
	var seen int64
	size, err := writeArchive(dst, db, testKey, manifest(), func(n int64) { seen = n })
	if err != nil {
		t.Fatal(err)
	}
	st, _ := os.Stat(dst)
	dbSize, _ := os.Stat(db)
	if size != st.Size() || seen != dbSize.Size() {
		t.Fatalf("size %d vs %d, read %d", size, st.Size(), seen)
	}
	if got := strings.Join(members(t, dst), ","); got != "manifest.json,lootarr.db,secret.key" {
		t.Fatal(got)
	}
	out := t.TempDir()
	m, err := Extract(dst, out)
	if err != nil {
		t.Fatal(err)
	}
	sum, n, _ := hashFile(db)
	if m.DBSha256 != sum || m.DBBytes != n || m.Kind != Manual || m.SchemaVersion != 430 {
		t.Fatalf("%+v", m)
	}
	if got, _ := os.ReadFile(filepath.Join(out, store.KeyFile)); !bytes.Equal(got, testKey) {
		t.Fatal("key")
	}
	if v, err := CheckDatabase(context.Background(), filepath.Join(out, store.DBFile)); err != nil || v == 0 {
		t.Fatalf("%d %v", v, err)
	}
	if _, err := os.Stat(dst + PartialSuffix); !os.IsNotExist(err) {
		t.Fatal("partial left")
	}
}

func TestWriteFailureLeavesNoPartial(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "a.tar.gz")
	if _, err := writeArchive(dst, filepath.Join(dir, "missing.db"), testKey, manifest(), nil); err == nil {
		t.Fatal("missing database accepted")
	}
	_ = os.MkdirAll(filepath.Join(dst, "x"), 0o700) // the final name is a folder
	if _, err := writeArchive(dst, realDB(t), testKey, manifest(), nil); err == nil {
		t.Fatal("rename over a folder succeeded")
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*"+PartialSuffix)); len(left) != 0 {
		t.Fatal(left)
	}
}

type member struct {
	name string
	body []byte
	kind byte
}

// craft writes an archive with exactly the given members.
func craft(t *testing.T, ms ...member) string {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, m := range ms {
		typ := m.kind
		if typ == 0 {
			typ = tar.TypeReg
		}
		_ = tw.WriteHeader(&tar.Header{Name: m.name, Mode: 0o600, Size: int64(len(m.body)), Typeflag: typ})
		_, _ = tw.Write(m.body)
	}
	_ = tw.Close()
	_ = gz.Close()
	p := filepath.Join(t.TempDir(), "x.tar.gz")
	_ = os.WriteFile(p, buf.Bytes(), 0o600)
	return p
}

func manifestFor(t *testing.T, db []byte) []byte {
	t.Helper()
	p := filepath.Join(t.TempDir(), "d")
	_ = os.WriteFile(p, db, 0o600)
	m := manifest()
	m.DBSha256, m.DBBytes, _ = hashFile(p)
	b, _ := jsonOf(m)
	return b
}

func TestExtractRefusesBrokenArchives(t *testing.T) {
	db := []byte("database bytes")
	good := manifestFor(t, db)
	key := testKey
	cases := map[string]string{
		"not gzip":       writeTemp(t, []byte("plain text")),
		"empty":          craft(t),
		"bad manifest":   craft(t, member{ManifestMember, []byte("{"), 0}),
		"key first":      craft(t, member{KeyMember, key, 0}),
		"no database":    craft(t, member{ManifestMember, good, 0}),
		"wrong sum":      craft(t, member{ManifestMember, good, 0}, member{DBMember, []byte("database bytez"), 0}, member{KeyMember, key, 0}),
		"wrong size":     craft(t, member{ManifestMember, good, 0}, member{DBMember, []byte("database"), 0}, member{KeyMember, key, 0}),
		"short key":      craft(t, member{ManifestMember, good, 0}, member{DBMember, db, 0}, member{KeyMember, key[:31], 0}),
		"long key":       craft(t, member{ManifestMember, good, 0}, member{DBMember, db, 0}, member{KeyMember, append(key, 1), 0}),
		"no key":         craft(t, member{ManifestMember, good, 0}, member{DBMember, db, 0}),
		"extra member":   craft(t, member{ManifestMember, good, 0}, member{DBMember, db, 0}, member{KeyMember, key, 0}, member{"x", nil, 0}),
		"absolute name":  craft(t, member{"/" + ManifestMember, good, 0}),
		"parent name":    craft(t, member{ManifestMember, good, 0}, member{"../" + DBMember, db, 0}),
		"symlink member": craft(t, member{ManifestMember, good, 0}, member{DBMember, nil, tar.TypeSymlink}),
	}
	whole := craft(t, member{ManifestMember, good, 0}, member{DBMember, db, 0}, member{KeyMember, key, 0})
	raw, _ := os.ReadFile(whole)
	cases["truncated gzip"] = writeTemp(t, raw[:len(raw)-20])
	for name, path := range cases {
		if _, err := Extract(path, t.TempDir()); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := Extract(whole, t.TempDir()); err != nil {
		t.Fatalf("the well-formed archive: %v", err)
	}
	if _, err := Extract(filepath.Join(t.TempDir(), "none"), t.TempDir()); err == nil || errors.Is(err, ErrInvalid) {
		t.Fatal("a missing file is not an invalid archive")
	}
}

func writeTemp(t *testing.T, b []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "f")
	_ = os.WriteFile(p, b, 0o600)
	return p
}

func TestCheckDatabaseFindsDamage(t *testing.T) {
	ctx := context.Background()
	db := realDB(t)
	raw, _ := os.ReadFile(db)
	broken := append([]byte(nil), raw...)
	for i := 4096; i < len(broken) && i < 4096*6; i++ {
		broken[i] = 0xAA
	}
	if _, err := CheckDatabase(ctx, writeTemp(t, broken)); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "damaged") {
		t.Fatalf("damaged page: %v", err)
	}
	if _, err := CheckDatabase(ctx, writeTemp(t, []byte("garbage"))); !errors.Is(err, ErrInvalid) {
		t.Fatalf("garbage: %v", err)
	}
}

func TestCheckDatabaseRefusesANewerSchema(t *testing.T) {
	ctx := context.Background()
	db := realDB(t)
	h, _ := openRW(db)
	_, _ = h.Exec("INSERT INTO schema_migrations (version) VALUES (999999)")
	h.Close()
	if _, err := CheckDatabase(ctx, db); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "newer lootarr") {
		t.Fatalf("%v", err)
	}
	h, _ = openRW(db)
	_, _ = h.Exec("DROP TABLE schema_migrations")
	h.Close()
	if _, err := CheckDatabase(ctx, db); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "unreadable") {
		t.Fatalf("%v", err)
	}
}
