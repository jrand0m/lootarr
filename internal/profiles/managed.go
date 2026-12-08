// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package profiles

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/store"
)

// Formats and profiles a profile-provider module maintains: they carry the
// module's origin, are read-only for the owner until detached, and change
// only through ApplyProvider, one transaction per plan.

// ObjectType names the two object kinds a provider declares.
type ObjectType string

const (
	TypeFormat  ObjectType = "format"
	TypeProfile ObjectType = "profile"
)

// tables and sections of each object type (formats when unknown).
var (
	tables   = map[ObjectType]store.QualityTable{TypeFormat: store.TableFormats, TypeProfile: store.TableProfiles}
	sections = map[ObjectType]string{TypeFormat: "customFormats", TypeProfile: "qualityProfiles"}
)

func (t ObjectType) table() store.QualityTable { return cmp.Or(tables[t], store.TableFormats) }

func (t ObjectType) section() string { return cmp.Or(sections[t], "customFormats") }

// PluginOrigin names the module maintaining an object.
type PluginOrigin struct {
	Module   string `json:"module"`
	Name     string `json:"name"`
	LocalKey string `json:"localKey"`
}

// ManagedError refuses an owner change to a plugin-managed object.
type ManagedError struct{ Module, Name string }

func (e ManagedError) Error() string {
	return "maintained by the plugin " + e.Name + "; detach it to change it"
}

// Errors of the managed paths.
var (
	ErrNotManaged = errors.New("not maintained by a plugin")
	ErrTaken      = errors.New("the key belongs to an object the plugin does not maintain")
)

func (s *Service) moduleName(id string) string {
	if s.d.ModuleName != nil {
		if n := s.d.ModuleName(id); n != "" {
			return n
		}
	}
	return id
}

func (s *Service) pluginOrigin(t store.QualityTable, key string) *PluginOrigin {
	o, ok := s.origins[t][key]
	if !ok {
		return nil
	}
	return &PluginOrigin{Module: o.Module, Name: s.moduleName(o.Module), LocalKey: o.LocalKey}
}

func (s *Service) refusePlugin(t store.QualityTable, key string) error {
	if po := s.pluginOrigin(t, key); po != nil {
		return ManagedError{Module: po.Module, Name: po.Name}
	}
	return nil
}

// ObjectInfo is one custom format or profile with where it comes from.
type ObjectInfo struct {
	Type   ObjectType      `json:"type"`
	Key    string          `json:"key"`
	Name   string          `json:"name"`
	Origin string          `json:"origin"` // database | config | plugin
	Module string          `json:"module,omitempty"`
	Local  string          `json:"localKey,omitempty"`
	Hash   string          `json:"hash,omitempty"`
	Doc    json.RawMessage `json:"doc"`
	// UsedBy counts the items using a profile, or the profiles scoring a format.
	UsedBy int `json:"usedBy"`
}

// Objects lists every custom format and profile in force (database and
// config), with origin and use.
func (s *Service) Objects(ctx context.Context) ([]ObjectInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.objects(ctx)
}

func (s *Service) objects(ctx context.Context) ([]ObjectInfo, error) {
	c := decide.CurrentCatalog()
	var out []ObjectInfo
	for _, f := range c.Formats() {
		out = append(out, s.info(TypeFormat, f.Key(), f.Name(), f.Doc(), len(c.UsedBy(f.Key()))))
	}
	for _, p := range c.Customs() {
		n, err := s.d.Repo.ProfileUse(ctx, p.Key())
		if err != nil {
			return nil, err
		}
		out = append(out, s.info(TypeProfile, p.Key(), p.Spec().Name, p.Doc(), n))
	}
	return out, nil
}

func (s *Service) info(t ObjectType, key, name string, doc any, used int) ObjectInfo {
	raw, _ := json.Marshal(doc)
	o := ObjectInfo{Type: t, Key: key, Name: name, Origin: "database", Doc: raw, UsedBy: used}
	if s.managed(t.section(), key) != nil {
		o.Origin = "config"
	} else if org, ok := s.origins[t.table()][key]; ok {
		o.Origin, o.Module, o.Local, o.Hash = "plugin", org.Module, org.LocalKey, org.Hash
	}
	return o
}

// Managed lists the objects a module maintains.
func (s *Service) Managed(ctx context.Context, module string) ([]ObjectInfo, error) {
	all, err := s.Objects(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(o ObjectInfo) bool { return o.Origin != "plugin" || o.Module != module }), nil
}

// Provider op actions.
const (
	// ActUpsert creates or replaces the object as maintained by the module.
	ActUpsert = "upsert"
	// ActRetire deletes the object when nothing uses it, else hands it to the owner.
	ActRetire = "retire"
	// ActRelease hands the object to the owner in place (uninstall).
	ActRelease = "release"
)

// ProviderOp is one change of a provider plan. Take lets an upsert claim an
// owner-owned object with the same key (adoption, re-attach); without it
// only new keys and the module's own objects are written.
type ProviderOp struct {
	Type     ObjectType
	Action   string
	Key      string
	LocalKey string
	Hash     string
	Format   *decide.FormatDoc
	Profile  *decide.ProfileDoc
	Take     bool
}

// ApplyResult lists the keys an apply touched, by outcome.
type ApplyResult struct {
	Created  []string `json:"created,omitempty"`
	Updated  []string `json:"updated,omitempty"`
	Deleted  []string `json:"deleted,omitempty"`
	Released []string `json:"released,omitempty"` // retired but in use, or released: now owner-owned
}

// Empty reports whether the apply changed nothing.
func (r ApplyResult) Empty() bool {
	return len(r.Created)+len(r.Updated)+len(r.Deleted)+len(r.Released) == 0
}

// ApplyError refuses a plan whose result would not compile.
type ApplyError struct{ Problems []decide.ObjectError }

func (e ApplyError) Error() string {
	return "the plan would leave invalid objects: " + joinErrors(e.Problems)
}

// joinErrors joins error texts with "; ".
func joinErrors[E error](errs []E) string {
	msgs := make([]string, len(errs))
	for i, e := range errs {
		msgs[i] = e.Error()
	}
	return strings.Join(msgs, "; ")
}

// staged is the service state an apply builds before committing it.
type staged struct {
	formats  []decide.FormatDoc
	profiles []decide.ProfileDoc
	origins  map[store.QualityTable]map[string]store.QualityOrigin
	saves    map[ObjectType][]string
	deletes  map[ObjectType][]string
	res      ApplyResult
	names    map[string]string
}

func (s *Service) stage() *staged {
	st := &staged{formats: slices.Clone(s.formats), profiles: slices.Clone(s.profiles), origins: emptyOrigins(),
		saves: map[ObjectType][]string{}, deletes: map[ObjectType][]string{}, names: map[string]string{}}
	for t, m := range s.origins {
		for k, o := range m {
			st.origins[t][k] = o
		}
	}
	return st
}

// ApplyProvider applies a provider plan in one transaction: formats before
// profiles, retires after upserts; a retired object still in use is handed
// to the owner instead of deleted. Nothing is written when any op is
// refused or the result would not compile. Each changed object gets one
// History entry with the actor plugin:<module>@<version>.
func (s *Service) ApplyProvider(ctx context.Context, module, version string, ops []ProviderOp) (ApplyResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.stage()
	if err := s.stageAll(ctx, st, module, ops); err != nil {
		return ApplyResult{}, err
	}
	if err := s.check(st); err != nil {
		return ApplyResult{}, err
	}
	if err := s.d.Repo.Batch(ctx, s.batch(st), s.d.Now()); err != nil {
		return ApplyResult{}, err
	}
	s.formats, s.profiles, s.origins = st.formats, st.profiles, st.origins
	s.rebuild()
	s.publishResult("plugin:"+module+"@"+version, st)
	return st.res, nil
}

// stageAll stages upserts (formats first) then removals (profiles first).
func (s *Service) stageAll(ctx context.Context, st *staged, module string, ops []ProviderOp) error {
	upserts := append(pick(ops, TypeFormat, true), pick(ops, TypeProfile, true)...)
	for _, op := range upserts {
		if err := s.stageUpsert(st, module, op); err != nil {
			return err
		}
	}
	for _, op := range append(pick(ops, TypeProfile, false), pick(ops, TypeFormat, false)...) {
		if err := s.stageRemoval(ctx, st, module, op); err != nil {
			return err
		}
	}
	return nil
}

// pick keeps the ops of one type that are (or are not) upserts, in order.
func pick(ops []ProviderOp, t ObjectType, upsert bool) []ProviderOp {
	var out []ProviderOp
	for _, op := range ops {
		if op.Type == t && (op.Action == ActUpsert) == upsert {
			out = append(out, op)
		}
	}
	return out
}

// upsertRefusal is why an upsert may not write its key: the config file
// sets it, another module maintains it, or the owner owns it unclaimed.
func (s *Service) upsertRefusal(st *staged, module string, op ProviderOp) error {
	var err error
	org, managed := st.origins[op.Type.table()][op.Key]
	switch {
	case s.managed(op.Type.section(), op.Key) != nil:
		err = ErrManaged
	case managed && org.Module != module:
		err = ManagedError{Module: org.Module, Name: s.moduleName(org.Module)}
	case st.exists(op.Type, op.Key) && !managed && !op.Take:
		err = ErrTaken
	default:
		return nil
	}
	return fmt.Errorf("%s %s: %w", op.Type, op.Key, err)
}

func (s *Service) stageUpsert(st *staged, module string, op ProviderOp) error {
	tbl := op.Type.table()
	if err := s.upsertRefusal(st, module, op); err != nil {
		return err
	}
	exists := st.exists(op.Type, op.Key)
	if op.Format != nil {
		d := *op.Format
		d.Key = op.Key
		st.formats, st.names[op.Key] = upsert(st.formats, d, formatKey), d.Name
	} else if op.Profile != nil {
		d := *op.Profile
		d.Key = op.Key
		st.profiles, st.names[op.Key] = upsert(st.profiles, d, profileKey), d.Name
	}
	st.origins[tbl][op.Key] = store.QualityOrigin{Module: module, LocalKey: op.LocalKey, Hash: op.Hash}
	st.saves[op.Type] = append(st.saves[op.Type], op.Key)
	if exists {
		st.res.Updated = append(st.res.Updated, op.Key)
	} else {
		st.res.Created = append(st.res.Created, op.Key)
	}
	return nil
}

func (st *staged) exists(t ObjectType, key string) bool {
	if t == TypeProfile {
		return indexOf(st.profiles, key, profileKey) >= 0
	}
	return indexOf(st.formats, key, formatKey) >= 0
}

func (st *staged) name(t ObjectType, key string) string {
	if t == TypeProfile {
		if i := indexOf(st.profiles, key, profileKey); i >= 0 {
			return st.profiles[i].Name
		}
	} else if i := indexOf(st.formats, key, formatKey); i >= 0 {
		return st.formats[i].Name
	}
	return key
}

// stageRemoval retires or releases one object the module maintains; keys it
// does not maintain are left alone.
func (s *Service) stageRemoval(ctx context.Context, st *staged, module string, op ProviderOp) error {
	tbl := op.Type.table()
	if org, ok := st.origins[tbl][op.Key]; !ok || org.Module != module || !st.exists(op.Type, op.Key) {
		return nil
	}
	st.names[op.Key] = st.name(op.Type, op.Key)
	inUse := op.Action == ActRelease
	if !inUse {
		n, err := st.use(ctx, s.d.Repo, op.Type, op.Key)
		if err != nil {
			return err
		}
		inUse = n > 0
	}
	delete(st.origins[tbl], op.Key)
	if inUse {
		st.saves[op.Type] = append(st.saves[op.Type], op.Key)
		st.res.Released = append(st.res.Released, op.Key)
		return nil
	}
	if op.Type == TypeProfile {
		st.profiles = slices.DeleteFunc(st.profiles, func(d decide.ProfileDoc) bool { return d.Key == op.Key })
	} else {
		st.formats = slices.DeleteFunc(st.formats, func(d decide.FormatDoc) bool { return d.Key == op.Key })
	}
	st.deletes[op.Type] = append(st.deletes[op.Type], op.Key)
	st.res.Deleted = append(st.res.Deleted, op.Key)
	return nil
}

// use counts the items using a profile, or the staged profiles scoring a
// format.
func (st *staged) use(ctx context.Context, r Repo, t ObjectType, key string) (int, error) {
	if t == TypeProfile {
		return r.ProfileUse(ctx, key)
	}
	n := 0
	for _, p := range st.profiles {
		if slices.ContainsFunc(p.Formats, func(f decide.ScoreDoc) bool { return f.Format == key }) {
			n++
		}
	}
	return n, nil
}

// check compiles the staged set; any problem with a touched object refuses
// the plan.
func (s *Service) check(st *staged) error {
	c := s.cfg()
	formats := mergeDocs(st.formats, c.CustomFormats, formatKey)
	profiles := mergeDocs(st.profiles, c.QualityProfiles, profileKey)
	_, problems := decide.BuildCatalog(formats, profiles)
	var bad []decide.ObjectError
	for _, p := range problems {
		if st.names[p.Key] != "" { // every staged key has its name recorded
			bad = append(bad, p)
		}
	}
	if len(bad) > 0 {
		return ApplyError{Problems: bad}
	}
	return nil
}

func (s *Service) batch(st *staged) []store.QualityOp {
	var ops []store.QualityOp
	for _, t := range []ObjectType{TypeFormat, TypeProfile} {
		for _, k := range st.saves[t] {
			ops = append(ops, store.QualityOp{Table: t.table(), Save: true, Object: st.object(t, k)})
		}
	}
	for _, t := range []ObjectType{TypeProfile, TypeFormat} {
		for _, k := range st.deletes[t] {
			ops = append(ops, store.QualityOp{Table: t.table(), Key: k})
		}
	}
	return ops
}

func (st *staged) object(t ObjectType, key string) store.QualityObject {
	var doc any
	if t == TypeProfile {
		doc = st.profiles[indexOf(st.profiles, key, profileKey)]
	} else {
		doc = st.formats[indexOf(st.formats, key, formatKey)]
	}
	raw, _ := json.Marshal(doc)
	return store.QualityObject{Key: key, Name: st.name(t, key), Doc: raw, Origin: st.origins[t.table()][key]}
}

func (s *Service) publishResult(actor string, st *staged) {
	typeOf := func(k string) ObjectType {
		if slices.Contains(st.saves[TypeProfile], k) || slices.Contains(st.deletes[TypeProfile], k) {
			return TypeProfile
		}
		return TypeFormat
	}
	for action, keys := range map[string][]string{"created": st.res.Created, "updated": st.res.Updated,
		"deleted": st.res.Deleted, "released": st.res.Released} {
		for _, k := range keys {
			s.publishAs(actor, string(typeOf(k)), k, st.names[k], action)
		}
	}
}

// Detach hands a plugin-managed object to the owner in place: same key,
// same items, no longer maintained. It returns the origin it had.
func (s *Service) Detach(ctx context.Context, t ObjectType, key string) (PluginOrigin, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	po := s.pluginOrigin(t.table(), key)
	if po == nil {
		return PluginOrigin{}, ErrNotManaged
	}
	st := s.stage()
	delete(st.origins[t.table()], key)
	obj := st.object(t, key)
	if err := s.d.Repo.Batch(ctx, []store.QualityOp{{Table: t.table(), Save: true, Object: obj}}, s.d.Now()); err != nil {
		return PluginOrigin{}, err
	}
	s.origins = st.origins
	s.publish(string(t), key, obj.Name, "detached")
	return *po, nil
}
