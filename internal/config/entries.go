// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package config

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

// Entry is a plugin instance defined outside the config file (in the web
// UI, stored in the database) as the config sees it. Values hold the plugin
// settings and the section's common fields; secret values are plain.
type Entry struct {
	Section string
	Key     domain.ObjectKey
	Plugin  string
	Name    string
	Enabled bool
	Values  map[string]any
}

// EntryError says why a stored entry was left out of the effective config.
type EntryError struct {
	Section string
	Key     domain.ObjectKey
	Fields  []FieldError
}

func (e EntryError) Error() string {
	msgs := make([]string, len(e.Fields))
	for i, f := range e.Fields {
		msgs[i] = f.Path + ": " + f.Msg
	}
	return e.Section + "." + string(e.Key) + ": " + strings.Join(msgs, "; ")
}

// errReference is the refusal of a ${env:…} or ${file:…} value outside the
// config file: the web UI must not read the environment or files.
const errReference = "references work only in the config file"

// CheckEntry validates an entry exactly as the config file decoder would
// validate the same entry in a file, and returns the instance it yields.
// Field errors name the field relative to the entry (url, template.body,
// on.0; the plugin choice is "plugin").
func CheckEntry(reg *plugin.Registry, e Entry) (Instance, []FieldError) {
	return decodeEntry(NewSchema(reg), e)
}

// WithEntries returns the effective config: c plus every entry whose
// section and key the config does not define (the config wins). Entries
// that no longer decode (their plugin is gone) are left out and reported.
// The receiver is never changed; without entries it is returned as is.
func (c *Config) WithEntries(entries []Entry) (*Config, []EntryError) {
	if len(entries) == 0 {
		return c, nil
	}
	out := *c
	out.Instances = cloneOrEmpty(c.Instances)
	out.tree = cloneOrEmpty(c.tree)
	var errs []EntryError
	for _, e := range entries {
		if c.Defines(e.Section, e.Key) {
			continue
		}
		inst, sub, fe := c.entry(e)
		if len(fe) > 0 {
			errs = append(errs, EntryError{Section: e.Section, Key: e.Key, Fields: fe})
			continue
		}
		out.ownSection(e.Section)
		out.Instances[e.Section][e.Key] = inst
		out.tree[e.Section].(tree)[string(e.Key)] = sub
	}
	return &out, errs
}

// Defines reports whether the config defines the instance key of section.
func (c *Config) Defines(section string, key domain.ObjectKey) bool {
	_, ok := c.Instances[section][key]
	return ok
}

// ownSection gives c its own copy of one section, so adding entries to it
// leaves the config it was copied from unchanged. Copying again is harmless:
// entries are few.
func (c *Config) ownSection(section string) {
	c.Instances[section] = cloneOrEmpty(c.Instances[section])
	t, _ := c.tree[section].(tree)
	c.tree[section] = cloneOrEmpty(t)
}

// cloneOrEmpty copies a map; a nil map becomes an empty one.
func cloneOrEmpty[M ~map[K]V, K comparable, V any](m M) M {
	if out := maps.Clone(m); out != nil {
		return out
	}
	return M{}
}

func (c *Config) entry(e Entry) (Instance, tree, []FieldError) {
	if c.schema == nil {
		return Instance{}, nil, []FieldError{{Path: "section", Msg: "this config cannot take stored entries"}}
	}
	return decodeEntryTree(c.schema, e)
}

func decodeEntry(s *Schema, e Entry) (Instance, []FieldError) {
	inst, _, errs := decodeEntryTree(s, e)
	return inst, errs
}

func decodeEntryTree(s *Schema, e Entry) (Instance, tree, []FieldError) {
	node := instanceNode(s, e.Section)
	if node == nil {
		return Instance{}, nil, []FieldError{{Path: "section", Msg: "unknown section " + e.Section}}
	}
	if _, err := domain.ParseObjectKey(string(e.Key)); err != nil {
		return Instance{}, nil, []FieldError{{Path: "key", Msg: "object key must match [a-z][a-z0-9]*"}}
	}
	r, refs := entryRaw(e)
	if len(refs) > 0 {
		return Instance{}, nil, refs
	}
	d := &decoder{s: s, locs: map[string]Location{}}
	prefix := e.Section + "." + string(e.Key)
	v, _ := d.value(node, r, prefix, Location{})
	if len(d.errs) > 0 {
		return Instance{}, nil, relative(d.errs, prefix)
	}
	t := v.(tree)
	return instanceOf(e.Section, e.Key, t), t, nil
}

// instanceNode is the instance schema of a plugin-instance section.
func instanceNode(s *Schema, section string) *Node {
	for _, f := range s.Root.Fields {
		if f.Name == section && f.Node.Kind == KindMap && f.Node.Elem.Kind == KindInstance {
			return f.Node.Elem
		}
	}
	return nil
}

// relative makes error paths relative to the entry; the type is "plugin".
func relative(errs Errors, prefix string) []FieldError {
	slices.SortStableFunc(errs, func(a, b FieldError) int { return strings.Compare(a.Path, b.Path) })
	out := make([]FieldError, len(errs))
	for i, e := range errs {
		e.Path = strings.TrimPrefix(strings.TrimPrefix(e.Path, prefix), ".")
		if e.Path == "type" {
			e.Path = "plugin"
		}
		out[i] = e
	}
	return out
}

// entryRaw renders an entry as the raw tree a file holding it would give,
// refusing every value that looks like a reference.
func entryRaw(e Entry) (*raw, []FieldError) {
	w := rawWriter{}
	r := w.node(e.Values, "")
	if r.leaf {
		r = newRaw(Location{})
	}
	r.kids["type"] = leafRaw(e.Plugin)
	r.kids["name"] = leafRaw(e.Name)
	r.kids["enabled"] = leafRaw(strconv.FormatBool(e.Enabled))
	if e.Name == "" {
		delete(r.kids, "name")
	}
	return r, w.refs
}

type rawWriter struct{ refs []FieldError }

func leafRaw(text string) *raw { return &raw{leaf: true, val: text, kids: map[string]*raw{}} }

func (w *rawWriter) node(v any, path string) *raw {
	switch x := v.(type) {
	case map[string]any:
		r := newRaw(Location{})
		for k, cv := range x {
			if cv != nil {
				r.kids[k] = w.node(cv, join(path, k))
			}
		}
		return r
	case []any:
		r := newRaw(Location{})
		for i, cv := range x {
			r.kids[strconv.Itoa(i)] = w.node(cv, join(path, strconv.Itoa(i)))
		}
		return r
	case []string:
		return w.node(anyList(x), path)
	case string:
		if _, _, ok := parseRef(x); ok {
			w.refs = append(w.refs, FieldError{Path: path, Msg: errReference})
		}
	}
	return leafRaw(formatLeaf(v))
}

func anyList(ss []string) []any {
	out := make([]any, len(ss))
	for i, s := range ss {
		out[i] = s
	}
	return out
}
