// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package configview

import (
	"strings"
	"unicode"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/importer"
	"github.com/jrand0m/lootarr/internal/naming"
)

// NamingView is the naming of every shown kind and how imports treat files.
type NamingView struct {
	Kinds  []KindNaming `json:"kinds"`
	Import ImportView   `json:"import"`
}

// KindNaming is one kind's effective naming with sample results.
type KindNaming struct {
	Kind           domain.MediaKind `json:"kind"`
	Rename         bool             `json:"rename"`
	Colon          string           `json:"colon"`
	ColonManagedBy *config.Managed  `json:"colonManagedBy,omitempty"`
	Templates      []Template       `json:"templates"`
	Examples       []naming.Example `json:"examples"`
}

// Template is one naming template with where the config sets it.
type Template struct {
	Field     string          `json:"field"`
	Label     string          `json:"label"`
	Doc       string          `json:"doc"`
	Template  string          `json:"template"`
	ManagedBy *config.Managed `json:"managedBy,omitempty"`
}

// ImportView is the import behaviour with the recycle rules the config sets.
type ImportView struct {
	importer.ImportFacts
	ManagedBy map[string]*config.Managed `json:"managedBy"`
}

// shownKinds are the kinds listed, in screen order.
var shownKinds = []domain.MediaKind{domain.KindTV, domain.KindMovie, domain.KindMusic, domain.KindBook}

// Naming builds the naming view: kinds that are not disabled, with their
// effective templates and examples.
func (v *View) Naming() NamingView {
	cfg := v.d.Config()
	out := NamingView{Kinds: []KindNaming{}}
	for _, k := range shownKinds {
		if v.d.Mode(k) != domain.ModeDisabled {
			out.Kinds = append(out.Kinds, kindNaming(cfg, k))
		}
	}
	modes := map[string]string{}
	out.Import.ManagedBy = map[string]*config.Managed{}
	for _, id := range importer.RecycleRules {
		modes[id] = v.d.RuleMode(id)
		if m := cfg.ManagedBy("automation.rules." + id + ".mode"); m != nil {
			out.Import.ManagedBy[id] = m
		}
	}
	out.Import.ImportFacts = importer.Facts(modes)
	return out
}

func kindNaming(cfg *config.Config, k domain.MediaKind) KindNaming {
	s := cfg.NamingFor(k)
	prefix := "naming." + string(k) + "."
	out := KindNaming{Kind: k, Rename: s.Rename, Colon: string(s.Colon), ColonManagedBy: cfg.ManagedBy(prefix + "colon"),
		Templates: []Template{}, Examples: naming.Examples(string(k), s)}
	if out.Examples == nil {
		out.Examples = []naming.Example{}
	}
	fields := config.NamingTemplates(k)
	slots := []string{s.Folder, s.Sub, s.File}
	if len(fields) == 2 { // no inner folder
		slots = []string{s.Folder, s.File}
	}
	for i, f := range fields {
		out.Templates = append(out.Templates, Template{Field: f.Field, Label: label(f.Field), Doc: f.Doc, Template: slots[i],
			ManagedBy: cfg.ManagedBy(prefix + f.Field)})
	}
	return out
}

// label turns a field name into its label: movieFolder → Movie folder.
func label(field string) string {
	var b strings.Builder
	for i, r := range field {
		switch {
		case i == 0:
			b.WriteRune(unicode.ToUpper(r))
		case unicode.IsUpper(r):
			b.WriteRune(' ')
			b.WriteRune(unicode.ToLower(r))
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
