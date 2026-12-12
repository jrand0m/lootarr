// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package backup

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/jrand0m/lootarr/internal/store"
)

// Archive members, in order.
const (
	ManifestMember = "manifest.json"
	DBMember       = "lootarr.db"
	KeyMember      = "secret.key"
)

// PartialSuffix marks an archive still being written; it is never listed.
const PartialSuffix = ".partial"

// ErrInvalid says an archive cannot be restored; the error names why.
var ErrInvalid = errors.New("backup archive is invalid")

const copyBuffer = 32 << 10

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}

// hashFile is the SHA-256 and size of a file.
func hashFile(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.CopyBuffer(h, f, make([]byte, copyBuffer))
	return hex.EncodeToString(h.Sum(nil)), n, err
}

// writeArchive writes dst from the database copy at dbPath and the key: the
// manifest first, then the database, then the key. It is written under a
// partial name and renamed once complete; a failure removes it. read, when
// set, is told how many database bytes went in so far.
func writeArchive(dst, dbPath string, key []byte, m Manifest, read func(int64)) (int64, error) {
	sum, n, err := hashFile(dbPath)
	if err != nil {
		return 0, err
	}
	m.DBSha256, m.DBBytes = sum, n
	tmp := dst + PartialSuffix
	err = writeMembers(tmp, dbPath, key, m, read)
	if err == nil {
		err = os.Rename(tmp, dst)
	}
	if err != nil {
		_ = os.Remove(tmp)
		return 0, err
	}
	st, err := os.Stat(dst)
	if err != nil {
		return 0, err
	}
	return st.Size(), nil
}

func writeMembers(path, dbPath string, key []byte, m Manifest, read func(int64)) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, _ := gzip.NewWriterLevel(f, gzip.BestSpeed) // the level is valid
	tw := tar.NewWriter(gz)
	manifest, _ := json.MarshalIndent(m, "", "  ") // plain fields always encode
	err = errors.Join(addBytes(tw, ManifestMember, manifest, m.CreatedAt), addFile(tw, dbPath, m, read),
		addBytes(tw, KeyMember, key, m.CreatedAt), tw.Close(), gz.Close())
	if err != nil {
		return err
	}
	return f.Sync()
}

func addBytes(tw *tar.Writer, name string, b []byte, at time.Time) error {
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(b)), ModTime: at, Typeflag: tar.TypeReg}); err != nil {
		return err
	}
	_, err := tw.Write(b)
	return err
}

func addFile(tw *tar.Writer, path string, m Manifest, read func(int64)) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := tw.WriteHeader(&tar.Header{Name: DBMember, Mode: 0o600, Size: m.DBBytes, ModTime: m.CreatedAt, Typeflag: tar.TypeReg}); err != nil {
		return err
	}
	_, err = io.CopyBuffer(tw, &counter{r: f, report: read}, make([]byte, copyBuffer))
	return err
}

// counter reports how much was read.
type counter struct {
	r      io.Reader
	n      int64
	report func(int64)
}

func (c *counter) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	if c.report != nil {
		c.report(c.n)
	}
	return n, err
}

// Extract unpacks an archive into dir (lootarr.db and secret.key) and checks
// it: the members and their order, the database checksum and the key size.
func Extract(archive, dir string) (Manifest, error) {
	f, err := os.Open(archive)
	if err != nil {
		return Manifest{}, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return Manifest{}, invalid("not a gzip file")
	}
	tr := tar.NewReader(gz)
	m, err := readManifest(tr)
	if err != nil {
		return m, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return m, err
	}
	if err := extractDB(tr, filepath.Join(dir, store.DBFile), m); err != nil {
		return m, err
	}
	return m, extractKey(tr, filepath.Join(dir, store.KeyFile))
}

// next reads the next header and wants it to be name.
func next(tr *tar.Reader, name string) (*tar.Header, error) {
	h, err := tr.Next()
	if err != nil {
		return nil, invalid("%s is missing or unreadable", name)
	}
	if h.Name != name || h.Typeflag != tar.TypeReg {
		return nil, invalid("unexpected member %q", h.Name)
	}
	return h, nil
}

func readManifest(tr *tar.Reader) (Manifest, error) {
	if _, err := next(tr, ManifestMember); err != nil {
		return Manifest{}, err
	}
	b, err := io.ReadAll(io.LimitReader(tr, 64<<10))
	if err != nil {
		return Manifest{}, invalid("manifest is unreadable")
	}
	m, err := ParseManifest(b)
	if err != nil {
		return m, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return m, nil
}

func extractDB(tr *tar.Reader, path string, m Manifest) error {
	h, err := next(tr, DBMember)
	if err != nil {
		return err
	}
	if h.Size != m.DBBytes {
		return invalid("database size differs from the manifest")
	}
	out, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	sum := sha256.New()
	_, err = io.CopyBuffer(io.MultiWriter(out, sum), tr, make([]byte, copyBuffer))
	err = errors.Join(err, out.Sync(), out.Close())
	if err != nil {
		return invalid("database is truncated: %v", err)
	}
	return checkSum(sum, m.DBSha256)
}

func checkSum(h hash.Hash, want string) error {
	if hex.EncodeToString(h.Sum(nil)) != want {
		return invalid("database checksum does not match")
	}
	return nil
}

func extractKey(tr *tar.Reader, path string) error {
	if _, err := next(tr, KeyMember); err != nil {
		return err
	}
	key, err := io.ReadAll(io.LimitReader(tr, store.KeySize+1))
	if err != nil || len(key) != store.KeySize {
		return invalid("secret key must be %d bytes", store.KeySize)
	}
	if h, err := tr.Next(); err != io.EOF {
		name := "?"
		if h != nil {
			name = h.Name
		}
		return invalid("unexpected member %q", name)
	}
	return os.WriteFile(path, key, 0o600)
}

// CheckDatabase wants an intact database this lootarr can open: SQLite's
// quick check passes and no migration is newer than this binary knows.
func CheckDatabase(ctx context.Context, path string) (int, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		return 0, err
	}
	var ok string
	err = db.QueryRowContext(ctx, "PRAGMA quick_check").Scan(&ok)
	db.Close()
	if err != nil || ok != "ok" {
		return 0, invalid("database is damaged")
	}
	v, err := store.CheckSchema(ctx, path)
	if errors.Is(err, store.ErrSchemaNewer) {
		return v, invalid("made by a newer lootarr; upgrade lootarr first")
	}
	if err != nil {
		return v, invalid("database is unreadable: %v", err)
	}
	return v, nil
}
