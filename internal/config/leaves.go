// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package config

import "strings"

// Leaf is one effective setting with its documentation and, when a source
// sets it, the marker of that source.
type Leaf struct {
	Key     string   `json:"key"`
	Value   string   `json:"value"`
	Doc     string   `json:"doc"`
	Managed *Managed `json:"managed,omitempty"`
}

// Leaves lists the settings of a top-level section in schema order: values,
// durations and lists of values. Secrets and named entries (maps, plugin
// instances, lists of sections) are left out. ok is false for an unknown
// section.
func (c *Config) Leaves(section string) ([]Leaf, bool) {
	for _, f := range c.schema.Root.Fields {
		if f.Name == section && f.Node.Kind == KindObject {
			t, _ := c.tree[section].(tree)
			return leavesOf(f.Node, t, section, c.ManagedBy), true
		}
	}
	return nil, false
}

// leavesOf walks an object node and its values (pure).
func leavesOf(n *Node, t tree, prefix string, managed func(key string) *Managed) []Leaf {
	out := []Leaf{}
	for _, f := range n.Fields {
		key := prefix + "." + f.Name
		switch {
		case f.Node.Kind == KindObject:
			child, _ := t[f.Name].(tree)
			out = append(out, leavesOf(f.Node, child, key, managed)...)
		case scalarNode(f.Node) || f.Node.Kind == KindList && scalarNode(f.Node.Elem):
			out = append(out, Leaf{Key: key, Value: leafText(t[f.Name]), Doc: f.Node.Doc, Managed: managed(key)})
		}
	}
	return out
}

// scalarNode is a plain value other than a secret.
func scalarNode(n *Node) bool {
	switch n.Kind {
	case KindObject, KindMap, KindList, KindInstance, KindSecret:
		return false
	}
	return true
}

func leafText(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			parts[i] = formatLeaf(e)
		}
		return strings.Join(parts, ", ")
	}
	return formatLeaf(v)
}
