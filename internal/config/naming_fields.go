// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package config

import "github.com/jrand0m/lootarr/internal/domain"

// NamingTemplate is one template field of a kind's naming and what it names.
type NamingTemplate struct {
	Field string
	Doc   string
}

// NamingTemplates lists a kind's template fields in folder, inner folder,
// file order; nil for a kind without naming.
func NamingTemplates(k domain.MediaKind) []NamingTemplate {
	var out []NamingTemplate
	for _, t := range namingTemplates[k] {
		out = append(out, NamingTemplate{Field: t.name, Doc: t.doc})
	}
	return out
}
