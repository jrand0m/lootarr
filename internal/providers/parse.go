// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package providers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plaintext"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// Limits on the non-object parts of a declaration.
const (
	MaxResultBytes = 1 << 20
	MaxSummary     = 10
	MaxWarnings    = 20
)

var localKeyRe = regexp.MustCompile(`^[a-z][a-z0-9]{0,23}$`)

// PathError is one reason a declaration was refused, at a path inside it
// ("formats.2.conditions.0.values.1").
type PathError struct {
	Path string `json:"field"`
	Msg  string `json:"message"`
}

func (e PathError) Error() string { return e.Path + ": " + e.Msg }

// Validated is a declaration that passed every check, converted into custom
// format and profile documents under stored keys. Only Parse makes one.
type Validated struct {
	module   string
	formats  []decide.FormatDoc
	profiles []decide.ProfileDoc
	local    map[string]string // stored key → local key, both object types
	summary  []string
	warnings []abi.Warning
	explain  []abi.Section
	hash     string
}

// Module is the id of the module that declared it.
func (v Validated) Module() string { return v.module }

// Formats are the format documents, in declaration order.
func (v Validated) Formats() []decide.FormatDoc { return slices.Clone(v.formats) }

// Profiles are the profile documents, in declaration order.
func (v Validated) Profiles() []decide.ProfileDoc { return slices.Clone(v.profiles) }

// Local is the local key of a stored key.
func (v Validated) Local(stored string) string { return v.local[stored] }

// Summary, Warnings and Explain are the declaration's texts.
func (v Validated) Summary() []string       { return slices.Clone(v.summary) }
func (v Validated) Warnings() []abi.Warning { return slices.Clone(v.warnings) }
func (v Validated) Explain() []abi.Section  { return slices.Clone(v.explain) }

// Hash is the SHA-256 of the canonical JSON of the converted documents.
func (v Validated) Hash() string { return v.hash }

// ObjectHash fingerprints one stored document.
func ObjectHash(doc any) string { return hashJSON(doc) }

type parser struct {
	host    abi.HostModel
	module  string
	errs    []PathError
	formats map[string]bool // declared local format keys
}

func (p *parser) add(path, format string, a ...any) {
	p.errs = append(p.errs, PathError{Path: path, Msg: fmt.Sprintf(format, a...)})
}

func (p *parser) text(path, s string, kind plaintext.Kind) string {
	out, err := plaintext.Check(s, kind)
	p.addErr(path, err)
	return out
}

// addErr records err at path when there is one.
func (p *parser) addErr(path string, err error) {
	if err != nil {
		p.add(path, "%v", err)
	}
}

func (p *parser) name(path, s string) string {
	if strings.TrimSpace(s) == "" {
		p.add(path, "is required")
		return s
	}
	return p.text(path, s, plaintext.Label)
}

// Parse validates a module's raw generate result against the host model and
// converts it. Any problem refuses the whole declaration; every problem is
// reported with its path.
func Parse(raw []byte, host abi.HostModel, moduleID string) (Validated, []PathError) {
	if len(raw) > MaxResultBytes {
		return Validated{}, []PathError{{Path: "result", Msg: fmt.Sprintf("is %d bytes; the limit is %d", len(raw), MaxResultBytes)}}
	}
	var d abi.Declaration
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		return Validated{}, []PathError{{Path: "result", Msg: "is not a valid declaration: " + err.Error()}}
	}
	p := &parser{host: host, module: moduleID, formats: map[string]bool{}}
	if !p.counts(d) {
		return Validated{}, p.errs
	}
	v := Validated{module: moduleID, local: map[string]string{}}
	formats := p.formatDocs(d.Formats, v.local)
	profiles := p.profileDocs(d.Profiles, v.local)
	v.summary, v.warnings, v.explain = p.texts(d)
	if len(p.errs) > 0 {
		return Validated{}, p.errs
	}
	v.formats, v.profiles = p.compile(formats, profiles)
	if len(p.errs) > 0 {
		return Validated{}, p.errs
	}
	v.hash = hashJSON(struct {
		F []decide.FormatDoc  `json:"formats"`
		P []decide.ProfileDoc `json:"profiles"`
	}{v.formats, v.profiles})
	return v, nil
}

// counts checks the limits before anything else, so a huge declaration is
// refused without walking it.
func (p *parser) counts(d abi.Declaration) bool {
	l := p.host.Limits
	check := func(path string, n, limit int) {
		if n > limit {
			p.add(path, "has %d entries; the limit is %d", n, limit)
		}
	}
	check("formats", len(d.Formats), l.Formats)
	check("profiles", len(d.Profiles), l.Profiles)
	check("summary", len(d.Summary), MaxSummary)
	check("warnings", len(d.Warnings), MaxWarnings)
	lines := 0
	for _, s := range d.Explain {
		lines += len(s.Lines)
	}
	check("explain", lines, l.ExplainLines)
	return len(p.errs) == 0
}

func (p *parser) key(path, k string, seen map[string]bool) {
	switch {
	case !localKeyRe.MatchString(k):
		p.add(path, "must start with a lower-case letter and use only lower-case letters and digits (at most 24)")
	case seen[k]:
		p.add(path, "%q is declared twice", k)
	}
	seen[k] = true
}

func (p *parser) formatDocs(decls []abi.FormatDecl, local map[string]string) []decide.FormatDoc {
	out := make([]decide.FormatDoc, 0, len(decls))
	for i, f := range decls {
		path := fmt.Sprintf("formats.%d", i)
		p.key(path+".key", f.Key, p.formats)
		doc := decide.FormatDoc{Key: StoredKey(p.module, f.Key), Name: p.name(path+".name", f.Name)}
		if len(f.Conditions) == 0 || len(f.Conditions) > p.host.Limits.ConditionsPerFormat {
			p.add(path+".conditions", "needs 1 to %d conditions", p.host.Limits.ConditionsPerFormat)
		}
		for j, c := range f.Conditions {
			doc.Conditions = append(doc.Conditions, p.condition(fmt.Sprintf("%s.conditions.%d", path, j), c))
		}
		local[doc.Key] = f.Key
		out = append(out, doc)
	}
	return out
}

func (p *parser) condition(path string, c abi.ConditionDecl) decide.ConditionDoc {
	doc := decide.ConditionDoc{Kind: decide.ConditionKind(c.Kind), Pattern: c.Pattern, Values: c.Values, Negate: c.Negate, Required: c.Required}
	if c.Min != 0 || c.Max != 0 {
		p.add(path+".min", "range conditions are not offered to providers")
	}
	if isRegexKind(p.host, c.Kind) {
		if c.Pattern == "" || len(c.Values) > 0 {
			p.add(path+".pattern", "a %s condition takes a pattern and no values", c.Kind)
		}
		return doc
	}
	p.valueCondition(path, c)
	return doc
}

// valueCondition checks a value condition against the host's closed list.
func (p *parser) valueCondition(path string, c abi.ConditionDecl) {
	allowed := hostValues(p.host, c.Kind)
	if c.Kind == abi.ConditionRegex || len(allowed) == 0 {
		p.add(path+".kind", "unknown condition kind %q", c.Kind)
		return
	}
	if c.Pattern != "" {
		p.add(path+".pattern", "a %s condition takes values, not a pattern", c.Kind)
	}
	if len(c.Values) == 0 {
		p.add(path+".values", "choose at least one value")
	}
	for k, v := range c.Values {
		if !slices.Contains(allowed, v) {
			p.add(fmt.Sprintf("%s.values.%d", path, k), "%q is not a %s value of this lootarr", v, c.Kind)
		}
	}
}

func (p *parser) quality(path, id string) {
	if !slices.ContainsFunc(p.host.Qualities, func(q abi.HostQuality) bool { return q.ID == id }) {
		p.add(path, "unknown quality %q", id)
	}
}

func (p *parser) profileDocs(decls []abi.ProfileDecl, local map[string]string) []decide.ProfileDoc {
	out := make([]decide.ProfileDoc, 0, len(decls))
	seen := map[string]bool{}
	for i, d := range decls {
		path := fmt.Sprintf("profiles.%d", i)
		p.key(path+".key", d.Key, seen)
		doc := decide.ProfileDoc{Key: StoredKey(p.module, d.Key), Name: p.name(path+".name", d.Name), Upgrades: d.Upgrades,
			MinFormatScore: d.MinScore, CutoffFormatScore: d.CutoffScore, MinUpgradeFormatScore: d.Step,
			Kinds: p.kinds(path+".kinds", d.Kinds), Groups: p.groups(path+".groups", d.Groups)}
		doc.Cutoff = p.cutoff(path+".cutoff", d.Cutoff, doc.Groups)
		if d.Ceilings != nil {
			doc.Ceilings = &decide.CeilingsDoc{Movie: d.Ceilings.Movie, Episode: d.Ceilings.Episode}
		}
		for j, s := range d.Scores {
			if !p.formats[s.Format] {
				p.add(fmt.Sprintf("%s.scores.%d.format", path, j), "names no format of this declaration (%q)", s.Format)
			}
			doc.Formats = append(doc.Formats, decide.ScoreDoc{Format: StoredKey(p.module, s.Format), Score: s.Score, Reject: s.Reject})
		}
		for j, s := range d.Sizes {
			p.quality(fmt.Sprintf("%s.sizes.%d.quality", path, j), s.Quality)
			doc.Sizes = append(doc.Sizes, decide.SizeDoc{Quality: decide.QualityID(s.Quality), Min: s.Min, Preferred: s.Preferred, Max: s.Max})
		}
		local[doc.Key] = d.Key
		out = append(out, doc)
	}
	return out
}

func (p *parser) kinds(path string, kinds []string) []domain.MediaKind {
	if len(kinds) == 0 {
		p.add(path, "choose tv, movie or both")
	}
	out := make([]domain.MediaKind, 0, len(kinds))
	for i, k := range kinds {
		if k != string(domain.KindTV) && k != string(domain.KindMovie) {
			p.add(fmt.Sprintf("%s.%d", path, i), "must be tv or movie")
		}
		out = append(out, domain.MediaKind(k))
	}
	return out
}

func (p *parser) groups(path string, decls []abi.GroupDecl) []decide.GroupDoc {
	out := make([]decide.GroupDoc, 0, len(decls))
	for i, g := range decls {
		gp := fmt.Sprintf("%s.%d", path, i)
		doc := decide.GroupDoc{Name: p.text(gp+".name", g.Name, plaintext.Label)}
		for j, q := range g.Qualities {
			p.quality(fmt.Sprintf("%s.qualities.%d", gp, j), q)
			doc.Qualities = append(doc.Qualities, decide.QualityID(q))
		}
		out = append(out, doc)
	}
	return out
}

// cutoff resolves a group name to the group's first quality; a quality id
// stands for itself.
func (p *parser) cutoff(path, cutoff string, groups []decide.GroupDoc) decide.QualityID {
	for _, g := range groups {
		if g.Name != "" && g.Name == cutoff && len(g.Qualities) > 0 {
			return g.Qualities[0]
		}
		if slices.Contains(g.Qualities, decide.QualityID(cutoff)) {
			return decide.QualityID(cutoff)
		}
	}
	p.add(path, "names no group or allowed quality (%q)", cutoff)
	return ""
}

func (p *parser) texts(d abi.Declaration) ([]string, []abi.Warning, []abi.Section) {
	summary := make([]string, 0, len(d.Summary))
	for i, s := range d.Summary {
		summary = append(summary, p.text(fmt.Sprintf("summary.%d", i), s, plaintext.Description))
	}
	warnings := make([]abi.Warning, 0, len(d.Warnings))
	for i, w := range d.Warnings {
		code := w.Code
		if !slices.Contains(abi.WarningCodes, code) {
			code = abi.WarnNotice
		}
		warnings = append(warnings, abi.Warning{Code: code, Text: p.text(fmt.Sprintf("warnings.%d.text", i), w.Text, plaintext.Description)})
	}
	explain := make([]abi.Section, 0, len(d.Explain))
	for i, s := range d.Explain {
		sec := abi.Section{Title: p.text(fmt.Sprintf("explain.%d.title", i), s.Title, plaintext.Label)}
		for j, l := range s.Lines {
			sec.Lines = append(sec.Lines, p.text(fmt.Sprintf("explain.%d.lines.%d", i, j), l, plaintext.Description))
		}
		explain = append(explain, sec)
	}
	return summary, warnings, explain
}

// compile runs the engine's own validation on every document and returns
// the normalised documents.
func (p *parser) compile(formats []decide.FormatDoc, profiles []decide.ProfileDoc) ([]decide.FormatDoc, []decide.ProfileDoc) {
	compiled := map[string]decide.CustomFormat{}
	fout := make([]decide.FormatDoc, 0, len(formats))
	for i, d := range formats {
		f, errs := decide.CompileFormat(d)
		for _, e := range errs {
			p.add(join(fmt.Sprintf("formats.%d", i), e.Path), "%s", e.Msg)
		}
		if len(errs) == 0 {
			compiled[d.Key] = f
			fout = append(fout, f.Doc())
		}
	}
	pout := make([]decide.ProfileDoc, 0, len(profiles))
	for i, d := range profiles {
		pr, errs := decide.CompileProfile(d, compiled)
		for _, e := range errs {
			p.add(join(fmt.Sprintf("profiles.%d", i), declPath(e.Path)), "%s", e.Msg)
		}
		if len(errs) == 0 {
			pout = append(pout, pr.Doc())
		}
	}
	return fout, pout
}

// join appends a document path to a declaration path ("" adds nothing).
func join(base, path string) string { return strings.TrimSuffix(base+"."+path, ".") }

// docPaths maps profile document field names onto declaration field names.
var docPaths = map[string]string{"formats": "scores", "minFormatScore": "minScore", "cutoffFormatScore": "cutoffScore",
	"minUpgradeFormatScore": "step"}

func declPath(path string) string {
	head, rest, found := strings.Cut(path, ".")
	if d, ok := docPaths[head]; ok {
		head = d
	}
	if found {
		return head + "." + rest
	}
	return head
}
