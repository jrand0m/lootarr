package federation

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/federation/peerdl"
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
	paths, err := s.confinedAll(files)
	if err != nil {
		return servedUnit{}, err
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
			return servedUnit{}, err
		}
	}
	if preparing != nil {
		return servedUnit{}, preparing
	}
	u.man.ETag = etagOf(u.man.Files)
	u.man.Release = s.releaseName(ctx, key, unit, base)
	return u, nil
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
	for _, p := range paths[1:] {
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
	obs, ok, err := s.d.Store.Observed(ctx, key.String())
	if err != nil || !ok || obs.LocalID == 0 || s.d.Library == nil {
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
	if err != nil {
		return "", false
	}
	return real, slices.ContainsFunc(s.d.Roots(f.Item.Kind), func(root string) bool { return inside(root, real) })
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
		writeFileError(w, errNotHeld)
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
