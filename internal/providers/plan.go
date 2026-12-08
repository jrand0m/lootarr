// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package providers

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/jrand0m/lootarr/internal/profiles"
)

// Plan actions.
const (
	ActCreate     = "create"
	ActUpdate     = "update"
	ActUnchanged  = "unchanged"
	ActRetire     = "retire"     // no longer declared and unused: deleted
	ActRetireKeep = "retireKeep" // no longer declared but in use: becomes owner-owned
	ActDetached   = "detached"   // declared, but the owner took it over: skipped
	ActConfig     = "config"     // declared, but the config file sets this key: skipped
)

// Change is one field that differs between the stored and the generated
// document.
type Change struct {
	Path   string `json:"path"`
	Before any    `json:"before"`
	After  any    `json:"after"`
}

// Entry is one object of a plan.
type Entry struct {
	Type     profiles.ObjectType `json:"type"`
	Key      string              `json:"key"`
	LocalKey string              `json:"localKey"`
	Name     string              `json:"name"`
	Action   string              `json:"action"`
	Changes  []Change            `json:"changes,omitempty"`
	UsedBy   int                 `json:"usedBy"`
}

// Plan is what applying a declaration would change.
type Plan struct {
	ID       string      `json:"planId"`
	Entries  []Entry     `json:"entries"`
	Adoption []Candidate `json:"adoption,omitempty"`
	ops      []profiles.ProviderOp
}

// Ops are the profile-service operations that carry the plan out.
func (p Plan) Ops() []profiles.ProviderOp { return slices.Clone(p.ops) }

// Empty reports whether applying the plan would write nothing.
func (p Plan) Empty() bool {
	return !slices.ContainsFunc(p.Entries, func(e Entry) bool { return writes(e.Action) })
}

func writes(action string) bool {
	return action == ActCreate || action == ActUpdate || action == ActRetire || action == ActRetireKeep
}

// Count counts the entries with one of the actions.
func (p Plan) Count(actions ...string) int {
	n := 0
	for _, e := range p.Entries {
		if slices.Contains(actions, e.Action) {
			n++
		}
	}
	return n
}

// Filter keeps the entries (and their ops) whose action keep accepts; the
// plan id is unchanged so a partial apply still refers to the same plan.
func (p Plan) Filter(keep func(Entry) bool) Plan {
	out := Plan{ID: p.ID, Adoption: p.Adoption}
	keys := map[string]bool{}
	for _, e := range p.Entries {
		if keep(e) {
			out.Entries = append(out.Entries, e)
			keys[string(e.Type)+":"+e.Key] = true
		}
	}
	for _, op := range p.ops {
		if keys[string(op.Type)+":"+op.Key] {
			out.ops = append(out.ops, op)
		}
	}
	return out
}

// State is what the plan needs to know about the provider besides its
// managed objects.
type State struct {
	Detached []string          // local keys the owner took over
	Adopted  map[string]string // local key → key of an adopted owner object
	// ShortName is appended to a generated name an owner object already uses.
	ShortName string
}

// differ holds one Diff's lookups.
type differ struct {
	v      Validated
	st     State
	byKey  map[string]profiles.ObjectInfo
	names  map[profiles.ObjectType]map[string]bool // owner names, lower-cased
	keyMap map[string]string                       // generated key → stored key
	plan   Plan
}

func objKey(t profiles.ObjectType, key string) string { return string(t) + ":" + key }

// Diff compares a validated declaration with every custom object in force
// and returns the plan (pure). Objects the module does not maintain are
// never written: detached or adopted-then-detached keys and config keys are
// listed and skipped.
func Diff(objs []profiles.ObjectInfo, v Validated, st State) Plan {
	d := &differ{v: v, st: st, byKey: map[string]profiles.ObjectInfo{}, keyMap: map[string]string{},
		names: map[profiles.ObjectType]map[string]bool{profiles.TypeFormat: {}, profiles.TypeProfile: {}}}
	for _, o := range objs {
		d.byKey[objKey(o.Type, o.Key)] = o
		if o.Origin != "plugin" || o.Module != v.Module() {
			d.names[o.Type][strings.ToLower(o.Name)] = true
		}
	}
	for _, f := range v.formats {
		d.keyMap[f.Key] = d.stored(f.Key)
	}
	for _, f := range v.formats {
		f.Key = d.keyMap[f.Key]
		d.declared(profiles.TypeFormat, f.Key, v.Local(d.generated(f.Key)), f.Name, func(name string) (any, profiles.ProviderOp) {
			fd := f
			fd.Name = name
			return fd, profiles.ProviderOp{Type: profiles.TypeFormat, Format: &fd}
		})
	}
	for _, p := range v.profiles {
		local := v.Local(p.Key)
		p.Key = d.stored(p.Key)
		p.Formats = slices.Clone(p.Formats)
		for i := range p.Formats {
			p.Formats[i].Format = d.keyMap[p.Formats[i].Format]
		}
		d.declared(profiles.TypeProfile, p.Key, local, p.Name, func(name string) (any, profiles.ProviderOp) {
			pd := p
			pd.Name = name
			return pd, profiles.ProviderOp{Type: profiles.TypeProfile, Profile: &pd}
		})
	}
	d.retired(objs)
	d.plan.ID = hashJSON(struct {
		Hash    string  `json:"hash"`
		Entries []Entry `json:"entries"`
	}{v.Hash(), withoutUse(d.plan.Entries)})
	return d.plan
}

// stored is where a generated key lives: the adopted owner object, else the
// generated key itself.
func (d *differ) stored(generated string) string {
	if k, ok := d.st.Adopted[d.v.Local(generated)]; ok {
		return k
	}
	return generated
}

// claimed reports whether the owner chose to have the module maintain the
// owner object at the local key's stored key (adopted or re-attached).
func (d *differ) claimed(local string) bool {
	_, ok := d.st.Adopted[local]
	return ok
}

func (d *differ) generated(stored string) string {
	for g, s := range d.keyMap {
		if s == stored {
			return g
		}
	}
	return stored
}

func withoutUse(es []Entry) []Entry {
	out := slices.Clone(es)
	for i := range out {
		out[i].UsedBy = 0
	}
	return out
}

// build makes the document (and its op) under the final name.
type build func(name string) (any, profiles.ProviderOp)

func (d *differ) declared(t profiles.ObjectType, key, local, name string, b build) {
	e := Entry{Type: t, Key: key, LocalKey: local, Name: name}
	cur, exists := d.byKey[objKey(t, key)]
	if exists {
		e.UsedBy = cur.UsedBy
	}
	if skip := d.skipped(local, key, cur, exists); skip != "" {
		e.Action = skip
	} else {
		if d.names[t][strings.ToLower(name)] && d.st.ShortName != "" {
			e.Name = fmt.Sprintf("%s (%s)", name, d.st.ShortName)
		}
		d.write(&e, cur, exists, b)
	}
	d.plan.Entries = append(d.plan.Entries, e)
}

// skipped names why a declared object is not written: detached, set by
// the config file, or owned by the owner without a claim; "" to write it.
func (d *differ) skipped(local, key string, cur profiles.ObjectInfo, exists bool) string {
	switch {
	case slices.Contains(d.st.Detached, local):
		return ActDetached
	case !exists:
		return ""
	case cur.Origin == "config":
		return ActConfig
	case cur.Origin == "database" && d.claimed(local):
		return "" // adoption or re-attach the owner chose
	case cur.Origin != "plugin" || cur.Module != d.v.Module():
		return ActDetached // owner-owned with this key (orphaned or taken over)
	}
	return ""
}

func (d *differ) write(e *Entry, cur profiles.ObjectInfo, exists bool, b build) {
	doc, o := b(e.Name)
	hash := ObjectHash(doc)
	switch {
	case !exists:
		e.Action = ActCreate
	case cur.Hash == hash:
		e.Action = ActUnchanged
		return
	default:
		e.Action = ActUpdate
		after, _ := json.Marshal(doc)
		e.Changes = changes(cur.Doc, after)
	}
	o.Action, o.Key, o.LocalKey, o.Hash = profiles.ActUpsert, e.Key, e.LocalKey, hash
	o.Take = cur.Origin == "database" // an existing owner object the owner chose to hand over
	d.plan.ops = append(d.plan.ops, o)
}

// retired lists the module's objects the declaration no longer names.
func (d *differ) retired(objs []profiles.ObjectInfo) {
	declared := map[string]bool{}
	for _, e := range d.plan.Entries {
		declared[objKey(e.Type, e.Key)] = true
	}
	var gone []profiles.ObjectInfo
	for _, o := range objs {
		if o.Origin == "plugin" && o.Module == d.v.Module() && !declared[objKey(o.Type, o.Key)] {
			gone = append(gone, o)
		}
	}
	// profiles first: a format is free once the profiles scoring it go
	sort.SliceStable(gone, func(i, j int) bool {
		return gone[i].Type == profiles.TypeProfile && gone[j].Type != profiles.TypeProfile
	})
	for _, o := range gone {
		action := ActRetire
		if o.UsedBy > 0 {
			action = ActRetireKeep
		}
		d.plan.Entries = append(d.plan.Entries, Entry{Type: o.Type, Key: o.Key, LocalKey: o.Local, Name: o.Name, Action: action, UsedBy: o.UsedBy})
		d.plan.ops = append(d.plan.ops, profiles.ProviderOp{Type: o.Type, Action: profiles.ActRetire, Key: o.Key})
	}
}

// changes lists the leaf fields that differ between two JSON documents.
func changes(before, after []byte) []Change {
	b, a := flatten(before), flatten(after)
	paths := map[string]struct{}{}
	for p := range b {
		paths[p] = struct{}{}
	}
	for p := range a {
		paths[p] = struct{}{}
	}
	var out []Change
	for p := range paths {
		if fmt.Sprint(b[p]) != fmt.Sprint(a[p]) {
			out = append(out, Change{Path: p, Before: b[p], After: a[p]})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

func flatten(doc []byte) map[string]any {
	var v any
	_ = json.Unmarshal(doc, &v) // documents are marshalled by the host
	out := map[string]any{}
	walk("", v, out)
	return out
}

func walk(path string, v any, out map[string]any) {
	switch t := v.(type) {
	case map[string]any:
		for k, c := range t {
			walk(dotted(path, k), c, out)
		}
	case []any:
		for i, c := range t {
			walk(dotted(path, fmt.Sprint(i)), c, out)
		}
	default:
		if path != "" {
			out[path] = v
		}
	}
}

// dotted appends a segment to a path ("" starts one).
func dotted(path, seg string) string { return strings.TrimPrefix(path+"."+seg, ".") }
