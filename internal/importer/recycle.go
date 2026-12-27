// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package importer

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/filecheck"
	"github.com/jrand0m/lootarr/internal/health"
	"github.com/jrand0m/lootarr/internal/rules"
	"github.com/jrand0m/lootarr/internal/store"
)

// Rule ids registered by the importer with the kernel rule runner.
const (
	RuleUpgradeReplace = "upgradereplace" // recycle the file an upgrade replaced
	RuleItemDelete     = "itemdelete"     // recycle the files of a deleted item
	RuleRecyclePurge   = "recyclepurge"   // delete old recycled files
)

// recycling are the rules that move files into the recycle area.
var recycling = []string{RuleUpgradeReplace, RuleItemDelete}

// RecycleKeep is how long recycled files stay before the purge rule removes them.
const RecycleKeep = 7 * day

const (
	day      = 24 * time.Hour
	keepDays = int(RecycleKeep / day)
)

// moveRecord is the undo payload of a recycle: where the file went and came
// from, and what a restore links it to again.
type moveRecord struct {
	From   string  `json:"from"` // original path
	To     string  `json:"to"`   // path inside the recycle area
	Relink *relink `json:"relink,omitempty"`
}

// relink is what a recycled library file was: the items it was linked to and
// its recorded quality.
type relink struct {
	Items []domain.ItemRef   `json:"items"`
	File  domain.LibraryFile `json:"file"`
}

// RegisterRules adds upgradereplace and itemdelete (live: moving to the
// recycle area is reversible) and recyclepurge (default purgeMode;
// destructive rules ship dry-run) to the runner.
func (s *Service) RegisterRules(r *rules.Runner, purgeMode rules.Mode) error {
	for id, when := range map[string][2]string{
		RuleUpgradeReplace: {"the file an upgrade replaced", "when an upgrade replaces a library file"},
		RuleItemDelete:     {"the files of a deleted item", "when an item is deleted with its files"}} {
		if err := r.Register(s.recycleRule(id, "Moves "+when[0]+" to the recycle area", when[1])); err != nil {
			return err
		}
	}
	return r.Register(rules.Rule{ID: RuleRecyclePurge, Mode: purgeMode, Cap: 100, Subject: "file",
		Description: "Deletes recycled files older than " + strconv.Itoa(keepDays) + " days",
		Find:        func(ctx context.Context) ([]rules.Candidate, error) { return s.purgeCandidates(ctx) },
		Recheck: func(_ context.Context, c rules.Candidate) (bool, error) {
			return s.reachable(c.Key) && exists(c.Key), nil
		},
		Act: s.purgeEntry})
}

// purgeEntry deletes one recycled file's entry folder, closes its recycle
// action as purged and logs it.
func (s *Service) purgeEntry(ctx context.Context, c rules.Candidate) (string, error) {
	if err := os.RemoveAll(filepath.Dir(c.Key)); err != nil { // one entry folder per recycled file
		return "", err
	}
	if id, ok := c.Evidence["action"].(int64); ok {
		s.warn("close purged recycle action", s.d.Rules.MarkPurged(ctx, id), "action", id)
	}
	at, _ := c.Evidence["recycledAt"].(time.Time)
	s.d.Log.Info("recycled file purged", "path", c.Key, "from", c.Evidence["from"], "age", s.d.Now().Sub(at).Round(time.Hour).String())
	return "", nil
}

func (s *Service) recycleRule(id, description, trigger string) rules.Rule {
	return rules.Rule{ID: id, Mode: rules.ModeLive, Description: description, Trigger: trigger, Subject: "file",
		Recheck: func(_ context.Context, c rules.Candidate) (bool, error) { return exists(c.Key), nil },
		Act: func(_ context.Context, c rules.Candidate) (string, error) {
			rl, _ := c.Evidence[evRelink].(*relink)
			return s.recycle(c.Key, rl)
		},
		Undo: s.undoRecycle}
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

// RecycleFolder is the hidden folder in each root folder that holds its
// recycled files, on the library's own file system. Payload scans skip it
// (hidden), and the library check only looks at files lootarr records.
const RecycleFolder = ".lootarr-recycle"

// RecycleHealthType is the health ref type of a recycle area.
const RecycleHealthType = "recycle"

// Reporter records health (health.Registry).
type Reporter interface {
	Report(ref domain.IntegrationRef, o health.Observation) domain.IntegrationHealth
	Get(ref domain.IntegrationRef) (domain.IntegrationHealth, bool)
}

// recycle moves path into <area>/<stamp>/<name> and returns the undo payload.
func (s *Service) recycle(path string, rl *relink) (string, error) {
	entry := filepath.Join(strconv.FormatInt(s.d.Now().UnixNano(), 10), filepath.Base(path))
	to, err := s.recycleTo(path, entry)
	if err != nil {
		return "", err
	}
	b, _ := json.Marshal(moveRecord{From: path, To: to, Relink: rl}) // plain values
	return string(b), nil
}

// recycleTo moves path into the recycle folder of its root folder, a rename
// on one file system. A file outside every root folder, or one the rename
// cannot move, goes to the data folder's area instead, copied only when its
// size fits there.
func (s *Service) recycleTo(path, entry string) (string, error) {
	if root, ok := s.rootFolderOf(path); ok {
		to := filepath.Join(root, RecycleFolder, entry)
		if inEntry(to, func() error { return renameTo(path, to) }) == nil {
			return to, nil
		}
	}
	to := filepath.Join(s.recycleDir(), entry)
	return to, inEntry(to, func() error { return move(path, to, s.d.FreeSpace) })
}

func renameTo(path, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	return rename(path, to)
}

// inEntry runs put, which moves a file into the entry folder of to; when it
// fails the entry folder is removed again (only if empty).
func inEntry(to string, put func() error) error {
	err := put()
	if err != nil {
		_ = os.Remove(filepath.Dir(to))
	}
	return err
}

// rootFolderOf is the configured root folder holding path, the deepest one
// when root folders nest.
func (s *Service) rootFolderOf(path string) (string, bool) { return filecheck.RootOf(s.roots(), path) }

func (s *Service) roots() []string {
	if s.d.Roots == nil {
		return nil
	}
	return s.d.Roots()
}

// recycleDir is the data folder's recycle area: files outside every root
// folder, files a rename could not move, and files recycled by older versions.
func (s *Service) recycleDir() string { return filepath.Join(s.d.DataDir, "recycle") }

// recycleRef is the health ref of the recycle area path is recycled into.
func (s *Service) recycleRef(path string) domain.IntegrationRef {
	area, ok := s.rootFolderOf(path)
	if !ok {
		area = s.recycleDir()
	}
	return domain.IntegrationRef{Type: RecycleHealthType, Key: domain.ObjectKey(area)}
}

// reportRecycle shows a failed recycle on Health and clears it on the next
// one that works; an area that never failed gets no record.
func (s *Service) reportRecycle(path string, err error) {
	if s.d.Health == nil {
		return
	}
	ref := s.recycleRef(path)
	if err == nil {
		if _, known := s.d.Health.Get(ref); known {
			s.d.Health.Report(ref, health.Observation{OK: true})
		}
		return
	}
	s.d.Health.Report(ref, health.Observation{Class: recycleClass(err),
		Message: "recycle failed: " + err.Error() + "; the replaced file stays in the library"})
}

// recycleClass is the health class of a recycle error (pure).
func recycleClass(err error) string {
	switch placeCode(err) {
	case CodeNoSpace:
		return health.ClassDiskFull
	case CodeRecycleFailed:
		return health.ClassConfig
	}
	return health.ClassPath
}

// purgeCandidates are recycled files older than RecycleKeep that still exist.
func (s *Service) purgeCandidates(ctx context.Context) ([]rules.Candidate, error) {
	var out []rules.Candidate
	for _, id := range recycling {
		err := s.d.RuleStore.ActedBefore(ctx, id, s.d.Now().Add(-RecycleKeep), func(a store.RuleAction) error {
			var m moveRecord
			if json.Unmarshal([]byte(a.Undo), &m) == nil && s.reachable(m.To) && exists(m.To) {
				out = append(out, rules.Candidate{Key: m.To, Ops: []string{"delete " + m.To},
					Evidence: map[string]any{"recycledAt": a.CreatedAt, "from": m.From, "action": a.ID,
						"ageDays": int(s.d.Now().Sub(a.CreatedAt) / day), "limits": map[string]any{"ageDays": keepDays}}})
			}
			return nil
		})
		if err != nil {
			return out, err
		}
	}
	return out, nil
}
