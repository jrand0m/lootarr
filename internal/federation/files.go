// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/daywindow"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/federation/peerdl"
	"github.com/jrand0m/lootarr/internal/health"
	"github.com/jrand0m/lootarr/internal/plugin"
)

// Serving files to peers: a manifest lists a unit's imported files by index
// with sizes and checksums, and each file is read in byte ranges. Files are
// opened read-only, only when they are regular files inside a root folder
// of their kind, and only for peers that share the kind. Concurrent
// uploads and their total rate are limited.

// fileState is the service's file-transfer state.
type fileState struct {
	sums    sumCache
	uploads uploads

	dlMu sync.Mutex
	dl   *peerdl.Downloader
}

// PeerDownloader is the downloader key of the peer download client.
const PeerDownloader domain.ObjectKey = "peer"

// StagingRef is the health record of the peer download folder.
var StagingRef = domain.IntegrationRef{Type: health.ClassConfig, Key: "peerstaging"}

// Downloader is the client that fetches units from peers; false while the
// federation does not run or no peer allows fetching from it.
func (s *Service) Downloader() (plugin.Downloader, bool) {
	if !s.running() || !slices.ContainsFunc(slices.Collect(maps.Values(s.d.Config().Peers)), fetchesFrom) {
		return nil, false
	}
	return s.peerDownloader(), true
}

// fetchesFrom reports whether a peer's files may be fetched at all.
func fetchesFrom(p config.FederationPeer) bool {
	return slices.Contains([]string{policyAutomatic, policyManual}, p.Fallback.Stalled) ||
		slices.Contains([]string{policyAutomatic, policyManual}, p.Fallback.NotFound) || p.Fallback.Held == policyAutomatic
}

// Fallback policies.
const (
	policyAutomatic = "automatic"
	policyManual    = "manual"
)

// peerDownloader starts the download client on first use.
func (s *Service) peerDownloader() *peerdl.Downloader {
	f := &s.files
	f.dlMu.Lock()
	defer f.dlMu.Unlock()
	if f.dl == nil {
		dir := s.d.Config().Transfers.StagingDir
		f.dl = peerdl.NewDownloader(peerdl.DownloaderConfig{Repo: s.d.Store, Dir: dir,
			Peer: s.peerSource, Clock: s.transferClock(), Health: s.stagingHealth, Staging: s.d.TransferStaging,
			MaxRunning: func() int { return s.d.Config().Transfers.MaxDownloads }, Free: s.freeSpace(dir),
			Away: func() error { return s.d.Storage.Check("", dir) }})
		s.warnErr("resume peer downloads", f.dl.Start(s.life))
	}
	return f.dl
}

// errFreeUnknown says the free space of the staging folder is unknown.
var errFreeUnknown = errors.New("free space unknown")

// freeSpace reads the free space of dir, or of its nearest existing
// parent while it does not exist yet; nil without a FreeSpace port.
func (s *Service) freeSpace(dir string) func() (int64, error) {
	if s.d.FreeSpace == nil {
		return nil
	}
	return func() (int64, error) {
		for p := filepath.Clean(dir); ; p = filepath.Dir(p) {
			if _, err := os.Stat(p); err == nil || p == filepath.Dir(p) {
				if n := s.d.FreeSpace(p); n > 0 {
					return n, nil
				}
				return 0, errFreeUnknown
			}
		}
	}
}

// stopDownloader interrupts the running transfers (Stop).
func (f *fileState) stopDownloader() {
	f.dlMu.Lock()
	dl := f.dl
	f.dlMu.Unlock()
	if dl != nil {
		dl.Stop()
	}
}

func (s *Service) stagingHealth(err error) {
	if err != nil {
		s.d.Health.Fail(StagingRef, health.ClassConfig, err.Error())
		return
	}
	s.d.Health.OK(StagingRef)
}

// peerSource reaches a configured peer's files.
func (s *Service) peerSource(id string) (peerdl.Peer, error) {
	p, ok := s.d.Config().Peers[id]
	if !ok {
		return peerdl.Peer{}, fmt.Errorf("peer %s is not configured", id)
	}
	base, err := peerBase(p, s.lookup())
	if err != nil {
		return peerdl.Peer{}, err
	}
	window, err := daywindow.Parse(p.Fallback.Window)
	open := func(item, unit string) peerdl.Source {
		return peerdl.NewHTTPSource(s.d.HTTP(id), base, s.node.id, p.Token.Value(), item, unit)
	}
	return peerdl.Peer{Open: open, Rate: p.Fallback.DownloadLimit, Window: window}, err
}

var (
	errNotHeld   = errors.New("no imported files for this unit")
	errPreparing = errors.New("checksums are being computed")
	errStale     = errors.New("the files changed")
)

// Retry hints, in seconds.
const (
	retryPreparing = "5"
	retryBusy      = "30"
	retryStorage   = "60"
)

// fileRoutes adds the file routes to the peer API.
func (s *Service) fileRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /federation/v1/items/{key}/manifest", s.peerRoute(s.serveManifest))
	mux.HandleFunc("GET /federation/v1/items/{key}/files/{index}", s.peerRoute(s.serveFile))
}

// servedUnit is a unit's manifest with the files behind it.
type servedUnit struct {
	man   peerdl.Manifest
	paths []string
}

func (s *Service) serveManifest(w http.ResponseWriter, r *http.Request, peer string) {
	u, err := s.requestedUnit(r, peer)
	if err != nil {
		writeFileError(w, err)
		return
	}
	writeJSON(w, r, u.man)
}

func (s *Service) serveFile(w http.ResponseWriter, r *http.Request, peer string) {
	u, err := s.requestedUnit(r, peer)
	if errors.Is(err, errPreparing) || err == nil && u.man.ETag != r.URL.Query().Get("etag") {
		err = errStale
	}
	i, ierr := strconv.Atoi(r.PathValue("index"))
	if err == nil && (ierr != nil || i < 0 || i >= len(u.paths)) {
		err = errNotHeld
	}
	if err != nil {
		writeFileError(w, err)
		return
	}
	s.upload(w, r, u.paths[i])
}

// requestedUnit reads the item and unit of a request and builds its manifest.
func (s *Service) requestedUnit(r *http.Request, peer string) (servedUnit, error) {
	key, err := crdt.ParseItemKey(r.PathValue("key"))
	if err != nil {
		return servedUnit{}, badRequest(err)
	}
	if !slices.Contains(s.sharedWith(peer), key.Kind()) {
		return servedUnit{}, apiError{http.StatusBadRequest, "kind_not_shared", fmt.Sprintf("%s is not shared with this peer", key.Kind())}
	}
	return s.unitManifest(r.Context(), key, r.URL.Query().Get("unit"))
}

func writeFileError(w http.ResponseWriter, err error) {
	var api apiError
	switch {
	case errors.As(err, &api):
		writeError(w, api)
	case errors.Is(err, domain.ErrStorageAway):
		w.Header().Set("Retry-After", retryStorage)
		writeError(w, apiError{http.StatusServiceUnavailable, "storage_away", "the files are on storage that is away; try again later"})
	case errors.Is(err, errNotHeld):
		writeError(w, apiError{http.StatusNotFound, "not_found", err.Error()})
	case errors.Is(err, errPreparing):
		w.Header().Set("Retry-After", retryPreparing)
		writeError(w, apiError{http.StatusAccepted, "preparing", err.Error()})
	case errors.Is(err, errStale):
		writeError(w, apiError{http.StatusPreconditionFailed, "bad_request", err.Error()})
	default:
		writeError(w, apiError{http.StatusInternalServerError, "internal", "the files cannot be read"})
	}
}

// unitManifest lists the unit's files with their checksums.
func (s *Service) unitManifest(ctx context.Context, key crdt.ItemKey, unit string) (servedUnit, error) {
	files, err := s.unitFiles(ctx, key, unit)
	if err != nil {
		return servedUnit{}, err
	}
	kind := key.Kind()
	if err := s.d.Storage.Check(kind); err != nil {
		return servedUnit{}, err
	}
	paths, err := s.confinedAll(files)
	if err != nil {
		return servedUnit{}, s.unreadable(ctx, kind)
	}
	u := servedUnit{man: peerdl.Manifest{Item: key.String(), Unit: unit, Quality: files[0].Quality}}
	base := commonDir(paths)
	var preparing error
	for i, f := range files {
		err := s.addServed(ctx, &u, i, sumKey(f), paths[i], base)
		if errors.Is(err, errPreparing) {
			preparing = err // ask for every missing checksum at once
			continue
		}
		if err != nil {
			return servedUnit{}, s.unreadable(ctx, kind)
		}
	}
	if preparing != nil {
		return servedUnit{}, preparing
	}
	u.man.ETag = etagOf(u.man.Files)
	u.man.Release = s.releaseName(ctx, key, unit, base)
	return u, nil
}

// unreadable is why files on record cannot be read: their storage was just
// lost, or lootarr no longer holds them (a peer gives up on that answer).
func (s *Service) unreadable(ctx context.Context, kind domain.MediaKind, paths ...string) error {
	return cmp.Or(s.d.Confirm.Check(ctx, kind, paths...), errNotHeld)
}

// confinedAll resolves every file of a unit; any file that may not be
// served withholds the unit.
func (s *Service) confinedAll(files []domain.LibraryFile) ([]string, error) {
	paths := make([]string, len(files))
	for i, f := range files {
		p, ok := s.confined(f)
		if !ok {
			return nil, errNotHeld
		}
		paths[i] = p
	}
	return paths, nil
}

func (s *Service) addServed(ctx context.Context, u *servedUnit, i int, id int64, path, base string) error {
	sum, ready, err := s.fileSum(ctx, id, path)
	switch {
	case err != nil:
		return errNotHeld
	case !ready:
		return errPreparing
	}
	fi, _ := os.Stat(path)
	name, _ := filepath.Rel(base, path)
	u.man.Files = append(u.man.Files, peerdl.ManifestFile{Index: i, Name: filepath.ToSlash(name), Size: fi.Size(), SHA256: sum})
	u.paths = append(u.paths, path)
	return nil
}

// sumKey keeps track files (their own id space) apart from other files in
// the checksum cache.
func sumKey(f domain.LibraryFile) int64 {
	if f.Item.Kind == domain.KindMusic {
		return -f.ID
	}
	return f.ID
}

func etagOf(files []peerdl.ManifestFile) string {
	h := sha256.New()
	for _, f := range files {
		fmt.Fprintf(h, "%s\x00%d\x00%s\n", f.Name, f.Size, f.SHA256)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// commonDir is the deepest folder holding every path.
func commonDir(paths []string) string {
	dir := filepath.Dir(paths[0])
	for _, p := range paths {
		for !strings.HasPrefix(p, dir+string(filepath.Separator)) && dir != filepath.Dir(dir) {
			dir = filepath.Dir(dir)
		}
	}
	return dir
}

// releaseName is the title this node's hint gives the unit, else the
// name of its folder.
func (s *Service) releaseName(ctx context.Context, key crdt.ItemKey, unit, base string) string {
	doc, err := loadItem(ctx, s.d.Store, key)
	if err == nil {
		for _, rh := range s.hintsOf(doc) {
			if rh.unit == unit {
				return rh.hint.Title
			}
		}
	}
	return filepath.Base(base)
}

// unitFiles lists the imported files of a unit of a replicated item.
func (s *Service) unitFiles(ctx context.Context, key crdt.ItemKey, unit string) ([]domain.LibraryFile, error) {
	obs, _, err := s.d.Store.Observed(ctx, key.String()) // none found has no local item
	if err != nil || obs.LocalID == 0 || s.d.Library == nil {
		return nil, errors.Join(errNotHeld, err)
	}
	t, ok := s.targetOf(ctx, libraryRef(key.Kind(), obs.LocalID), unit)
	if !ok {
		return nil, errNotHeld
	}
	var files []domain.LibraryFile
	for _, item := range s.unitItems(ctx, t) {
		fs, err := s.d.Library.FilesOf(ctx, item)
		if err != nil {
			return nil, err
		}
		files = append(files, fs...)
	}
	if len(files) == 0 {
		return nil, errNotHeld
	}
	return files, nil
}

// unitItems are the library items of a target: the episodes of a season
// pack, else the target itself.
func (s *Service) unitItems(ctx context.Context, t Target) []domain.ItemRef {
	if t.Item.Variant != domain.VariantSeries {
		return []domain.ItemRef{t.Item}
	}
	eps, _ := s.d.TV.Episodes(ctx, t.Item.ID)
	var out []domain.ItemRef
	for _, e := range eps {
		if e.Season == t.Season {
			out = append(out, e.Ref())
		}
	}
	return out
}

// confined is the file's path when it is a regular file (not a symlink)
// inside a root folder of its kind.
func (s *Service) confined(f domain.LibraryFile) (string, bool) {
	fi, err := os.Lstat(f.Path)
	if err != nil || !fi.Mode().IsRegular() || s.d.Roots == nil {
		return "", false
	}
	real, err := filepath.EvalSymlinks(f.Path)
	return real, err == nil && slices.ContainsFunc(s.d.Roots(f.Item.Kind), func(root string) bool { return inside(root, real) })
}

func inside(root, path string) bool {
	r, err := filepath.EvalSymlinks(root)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(r, path)
	return err == nil && filepath.IsLocal(rel)
}

// uploads counts the files being served and paces them together.
type uploads struct {
	mu     sync.Mutex
	n      int
	rate   int64
	bucket *peerdl.Bucket
}

func (u *uploads) acquire(limit int, rate int64, clock peerdl.Clock) (*peerdl.Bucket, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.n >= limit {
		return nil, false
	}
	u.n++
	if rate != u.rate || u.bucket == nil {
		u.rate, u.bucket = rate, peerdl.NewBucket(rate, clock)
	}
	return u.bucket, true
}

func (u *uploads) release() {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.n--
}

func (s *Service) transferClock() peerdl.Clock {
	if s.d.TransferClock != nil {
		return s.d.TransferClock
	}
	return peerdl.SystemClock{}
}

// upload serves one file read-only, with byte ranges, within the upload limits.
func (s *Service) upload(w http.ResponseWriter, r *http.Request, path string) {
	cfg := s.d.Config().Transfers
	bucket, ok := s.files.uploads.acquire(max(cfg.MaxUploads, 1), cfg.UploadLimit, s.transferClock())
	if !ok {
		w.Header().Set("Retry-After", retryBusy)
		writeError(w, apiError{http.StatusServiceUnavailable, "busy", "too many uploads"})
		return
	}
	defer s.files.uploads.release()
	f, err := os.Open(path)
	if err != nil {
		writeFileError(w, s.unreadable(r.Context(), "", path))
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		writeFileError(w, err)
		return
	}
	http.ServeContent(w, r, "", fi.ModTime(), paced{ReadSeeker: f, ctx: r.Context(), bucket: bucket})
}

// paced reads through the upload bucket.
type paced struct {
	io.ReadSeeker
	ctx    context.Context
	bucket *peerdl.Bucket
}

func (p paced) Read(b []byte) (int, error) {
	n, err := p.ReadSeeker.Read(b)
	if werr := p.bucket.Wait(p.ctx, n); werr != nil && n > 0 {
		return n, werr
	}
	return n, err
}
