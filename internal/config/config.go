// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package config

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/naming"
	"github.com/jrand0m/lootarr/internal/plugin"
)

// maxFileSize is the size above which a config file is refused.
const maxFileSize = 5 << 20

// Source is the one source chosen for this start.
type Source struct {
	Kind    SourceKind `json:"kind"`
	Path    string     `json:"path,omitempty"`
	Ignored []string   `json:"ignored,omitempty"` // LOOTARR_* / --args ignored because a file won
}

// Inputs is everything source selection may look at; cmd fills it from the
// process, tests fill it by hand.
type Inputs struct {
	Args     []string // config args (subcommand flags removed)
	Environ  []string // KEY=VALUE
	Resolver Resolver
	ReadFile func(string) ([]byte, error)
	Exists   func(string) bool
	Home     string
	XDG      string // $XDG_CONFIG_HOME
}

// OSInputs builds Inputs from the running process.
func OSInputs(args []string) Inputs {
	home, _ := os.UserHomeDir()
	return Inputs{
		Args: args, Environ: os.Environ(), Resolver: OSResolver(), ReadFile: os.ReadFile,
		Exists: func(p string) bool { st, err := os.Stat(p); return err == nil && !st.IsDir() },
		Home:   home, XDG: os.Getenv("XDG_CONFIG_HOME"),
	}
}

// RootFolder is one library root.
type RootFolder struct {
	Path string           `json:"path"`
	Kind domain.MediaKind `json:"kind"`
}

// Instance is one configured plugin instance.
type Instance struct {
	Section  string            `json:"section"`
	Key      domain.ObjectKey  `json:"key"`
	Type     string            `json:"type"`
	Name     string            `json:"name"`
	Enabled  bool              `json:"enabled"`
	Settings plugin.Settings   `json:"-"` // secrets resolved to plain strings for the plugin
	Refs     map[string]string `json:"-"` // setting key → the reference a secret was given as (${env:…}, ${file:…})
	Loc      Location          `json:"location"`
}

// Config is the validated configuration. Bootstrap values are typed fields;
// the full tree is kept for export and live-change detection.
type Config struct {
	Server struct {
		Address      string
		BasePath     string
		PublicURL    string // without a trailing slash; empty when unset
		EgressAllow  []string
		RateLearning RateLearning
	}
	Data struct {
		Dir     string
		Umask   int
		Backups Backups
	}
	Cache       Cache
	Log         Log
	Auth        struct{ Mode string }
	MediaKinds  map[domain.MediaKind]domain.KindMode
	RootFolders []RootFolder
	// RuleModes maps rule id → configured mode (automation.rules.<id>.mode).
	RuleModes map[string]string
	// Rotation is automation.rotation: the download queue rotation.
	Rotation Rotation
	// NiceIndexing is automation.niceIndexing.
	NiceIndexing NiceIndexing
	// RepeatedFailures is automation.repeatedFailures.
	RepeatedFailures RepeatedFailures
	// TorrentLifecycle is automation.torrentLifecycle.
	TorrentLifecycle TorrentLifecycle
	// Import is the import section.
	Import Import
	// PriorityMax is automation.priority.max: how many downloads may be
	// prioritised at once.
	PriorityMax int
	// Legacy maps a compatibility API app (sonarr, radarr, …) → enabled.
	Legacy map[string]bool
	// MCP is the assistant endpoint's settings.
	MCP MCP
	// Federation is the federation section.
	Federation Federation
	// Plugins is the plugin-module section.
	Plugins Plugins
	// CustomFormats and QualityProfiles are the config-file documents, by key.
	CustomFormats   []decide.FormatDoc
	QualityProfiles []decide.ProfileDoc
	// Naming is each kind's folder and file naming.
	Naming map[domain.MediaKind]naming.Scheme
	// DefaultProfiles maps tv and movie → the profile key new items get.
	DefaultProfiles map[domain.MediaKind]string
	// ProfileProviders are the profileProviders entries, by key.
	ProfileProviders map[domain.ObjectKey]Instance
	// MigrationSources are the migration.sources entries, by name.
	MigrationSources map[string]MigrationSource
	// Instances maps section (indexers, downloadClients, …) → key → instance.
	Instances map[string]map[domain.ObjectKey]Instance
	Source    Source
	Warnings  []string

	schema *Schema
	tree   tree
	locs   map[string]Location
}

// Location returns where a dotted key was set (zero when defaulted).
func (c *Config) Location(path string) Location { return c.locs[path] }

// Managed says a value is set by the active config source, so the UI shows it
// read-only: the dotted key and where it is set (the file path, or the
// argument or environment variable name). It never holds the value.
type Managed struct {
	Key  string     `json:"key"`
	Kind SourceKind `json:"kind"`
	File string     `json:"file,omitempty"`
	Name string     `json:"name,omitempty"`
}

// ManagedAt is the managed marker of key set at loc; nil when defaulted.
func ManagedAt(key string, loc Location) *Managed {
	if loc.Kind == "" || loc.Kind == SourceDefaults {
		return nil
	}
	return &Managed{Key: key, Kind: loc.Kind, File: loc.File, Name: loc.Name}
}

// ManagedBy is the managed marker of a dotted key; nil when defaulted.
func (c *Config) ManagedBy(key string) *Managed {
	if c == nil {
		return nil
	}
	return ManagedAt(key, c.locs[key])
}

// Load selects the source, reads it, validates everything and returns the
// Config, or Errors listing every failure.
func Load(in Inputs, reg *plugin.Registry) (*Config, error) {
	src, err := Select(in)
	if err != nil {
		return nil, err
	}
	return LoadFrom(src, in, reg)
}

// LoadFrom reads an already-selected source (the watcher reloads this way).
func LoadFrom(src Source, in Inputs, reg *plugin.Registry) (*Config, error) {
	r, err := readSource(src, in)
	if err != nil {
		return nil, err
	}
	s := NewSchema(reg)
	t, locs, warns, err := s.decode(r, in.Resolver, src.Kind == SourceFile)
	if err != nil {
		return nil, err
	}
	if src.Kind == SourceFile {
		src.Ignored = ignoredKeys(in, r)
	}
	c := build(s, t)
	if errs := cacheErrors(c.Cache, locs); len(errs) > 0 {
		return nil, errs
	}
	c.Source, c.Warnings, c.locs = src, warns, locs
	if errs := c.sectionErrors(); len(errs) > 0 {
		return nil, errs
	}
	for section, m := range c.Instances {
		for k, inst := range m {
			inst.Loc = locs[section+"."+string(k)]
			m[k] = inst
		}
	}
	c.Warnings = append(c.Warnings, c.settingWarnings(s.Plugins)...)
	c.Warnings = append(c.Warnings, c.lifecycleWarnings()...)
	if len(src.Ignored) > 0 {
		c.Warnings = append(c.Warnings, "config file in use; ignored keys from other sources: "+strings.Join(src.Ignored, ", "))
	}
	return c, nil
}

// settingWarnings are the plugin setting warnings of every instance, each
// with its dotted key and where it is set, in key order.
func (c *Config) settingWarnings(reg *plugin.Registry) []string {
	var out []string
	for _, section := range slices.Sorted(maps.Keys(c.Instances)) {
		for _, key := range slices.Sorted(maps.Keys(c.Instances[section])) {
			inst := c.Instances[section][key]
			r, _ := reg.Get(inst.Type)
			for _, w := range r.Manifest.Warnings(inst.Settings) {
				path := section + "." + string(key) + "." + w.Key
				out = append(out, fmt.Sprintf("%s (%s): %s", path, c.locs[path], w.Message))
			}
		}
	}
	return out
}

// sectionErrors runs the checks that span the fields of one section: the
// first section with errors reports them.
func (c *Config) sectionErrors() Errors {
	if errs := c.checkQuality(); len(errs) > 0 {
		return errs
	}
	return c.federationErrors()
}

func readSource(src Source, in Inputs) (*raw, error) {
	switch src.Kind {
	case SourceFile:
		data, err := in.ReadFile(src.Path)
		if err != nil {
			return nil, fmt.Errorf("config file %s: %w", src.Path, err)
		}
		if len(data) > maxFileSize {
			return nil, fmt.Errorf("config file %s is larger than 5 MiB", src.Path)
		}
		return fromYAML(src.Path, data)
	case SourceArgs:
		return fromArgs(in.Args)
	case SourceEnv:
		return fromEnv(in.Environ)
	}
	return newRaw(Location{Kind: SourceDefaults}), nil
}

// Select picks the one config source in this order: explicit file → default file locations →
// named args → LOOTARR_* env → defaults.
func Select(in Inputs) (Source, error) {
	if p := explicitFile(in); p != "" {
		if !in.Exists(p) {
			return Source{}, fmt.Errorf("config file %s not found", p)
		}
		return Source{Kind: SourceFile, Path: p}, nil
	}
	for _, p := range defaultFiles(in) {
		if in.Exists(p) {
			return Source{Kind: SourceFile, Path: p}, nil
		}
	}
	for _, a := range in.Args {
		if _, _, ok := configArg(a); ok {
			return Source{Kind: SourceArgs}, nil
		}
	}
	if len(configEnvNames(in.Environ)) > 0 {
		return Source{Kind: SourceEnv}, nil
	}
	return Source{Kind: SourceDefaults}, nil
}

func explicitFile(in Inputs) string {
	for _, a := range in.Args {
		if k, v, ok := strings.Cut(strings.TrimPrefix(a, "--"), "="); ok && strings.HasPrefix(a, "--") && strings.EqualFold(k, "configFile") {
			return v
		}
	}
	for _, kv := range in.Environ {
		if k, v, _ := strings.Cut(kv, "="); strings.EqualFold(k, envPrefix+"CONFIGFILE") && v != "" {
			return v
		}
	}
	return ""
}

func defaultFiles(in Inputs) []string {
	dirs := []string{"/etc/lootarr"}
	if in.XDG != "" {
		dirs = append(dirs, filepath.Join(in.XDG, "lootarr"))
	}
	if in.Home != "" {
		dirs = append(dirs, filepath.Join(in.Home, ".config", "lootarr"))
	}
	var out []string
	for _, d := range dirs {
		out = append(out, filepath.Join(d, "lootarr.yml"), filepath.Join(d, "lootarr.yaml"))
	}
	return append(out, "lootarr.yml", "lootarr.yaml")
}

// ignoredKeys names LOOTARR_* env keys and --args a file source ignores,
// minus variables the file references through ${env:…}.
func ignoredKeys(in Inputs, r *raw) []string {
	refs := map[string]bool{}
	collectEnvRefs(r, refs)
	var out []string
	for _, n := range configEnvNames(in.Environ) {
		if !refs[n] {
			out = append(out, n)
		}
	}
	for _, a := range in.Args {
		if k, _, ok := configArg(a); ok {
			out = append(out, "--"+k)
		}
	}
	sort.Strings(out)
	return out
}

func collectEnvRefs(r *raw, refs map[string]bool) {
	if scheme, target, ok := parseRef(r.val); r.leaf && ok && scheme == "env" {
		refs[target] = true
	}
	for _, c := range r.kids {
		collectEnvRefs(c, refs)
	}
}

// build lifts the typed tree into Config's accessors.
func build(s *Schema, t tree) *Config {
	c := &Config{schema: s, tree: t, MediaKinds: map[domain.MediaKind]domain.KindMode{},
		Instances: map[string]map[domain.ObjectKey]Instance{}}
	c.Server.Address = str(t, "server", "address")
	c.Server.BasePath = str(t, "server", "basePath")
	c.Server.PublicURL = strings.TrimSuffix(str(t, "server", "publicUrl"), "/")
	c.Data.Dir = str(t, "data", "dir")
	c.Data.Umask, _ = ParseUmask(str(t, "data", "umask")) // validated by the schema
	for _, h := range t["server"].(tree)["egressAllow"].([]any) {
		c.Server.EgressAllow = append(c.Server.EgressAllow, h.(string))
	}
	c.Server.RateLearning = rateLearningOf(t["server"].(tree))
	c.Log = logOf(t)
	c.Data.Backups = backupsOf(t)
	c.Auth.Mode = str(t, "auth", "mode")
	for k, v := range t["mediaKinds"].(tree) {
		c.MediaKinds[domain.MediaKind(k)] = domain.KindMode(v.(tree)["mode"].(string))
	}
	c.DefaultProfiles = defaultProfiles(t)
	c.ProfileProviders = instances(ProfileProvidersSection, t[ProfileProvidersSection].(tree))
	for _, v := range t["rootFolders"].([]any) {
		f := v.(tree)
		c.RootFolders = append(c.RootFolders, RootFolder{Path: f["path"].(string), Kind: domain.MediaKind(f["kind"].(string))})
	}
	for _, k := range instanceSections {
		c.Instances[k.Section()] = instances(k.Section(), t[k.Section()].(tree))
	}
	c.RuleModes = ruleModes(t)
	c.Rotation = rotationOf(t)
	c.NiceIndexing = niceIndexingOf(t)
	c.RepeatedFailures = repeatedFailuresOf(t)
	c.TorrentLifecycle = torrentLifecycleOf(t)
	c.Import = Import{ScanInterval: durOf(t["import"].(tree)["scanInterval"]),
		WaitForStorage: boolOf(t["import"].(tree)["waitForStorage"])}
	c.PriorityMax = intOf(t["automation"].(tree)["priority"].(tree)["max"])
	c.Legacy = legacyApps(t)
	c.MCP = mcpOf(t)
	c.Cache = cacheOf(t)
	c.Plugins = pluginsOf(t)
	c.CustomFormats, c.QualityProfiles = formatDocs(t), profileDocs(t)
	c.Naming = namingOf(t)
	c.MigrationSources = migrationSourcesOf(t)
	c.Federation = federationOf(t, c.Data.Dir)
	return c
}

// namingDefaults are the built-in schemes of the kinds the naming section covers.
var namingDefaults = map[domain.MediaKind]func() naming.Scheme{
	domain.KindTV: naming.DefaultTV, domain.KindMovie: naming.DefaultMovie, domain.KindMusic: naming.DefaultMusic,
	domain.KindBook: naming.DefaultBook,
}

func namingOf(t tree) map[domain.MediaKind]naming.Scheme {
	out := map[domain.MediaKind]naming.Scheme{}
	section, _ := t["naming"].(tree)
	for _, k := range namingKinds {
		kt, _ := section[string(k)].(tree)
		tmpl := namingTemplates[k]
		s := naming.Scheme{}
		s.Rename, _ = kt["rename"].(bool)
		colon, _ := kt["colon"].(string)
		s.Colon = naming.ColonMode(colon)
		slots := []*string{&s.Folder, &s.Sub, &s.File}
		if len(tmpl) == 2 { // no inner folder
			slots = []*string{&s.Folder, &s.File}
		}
		for i, f := range tmpl {
			*slots[i], _ = kt[f.name].(string)
		}
		out[k] = s.Or(namingDefaults[k]())
	}
	return out
}

// NamingFor is a kind's naming; the built-in naming when there is no config
// or the kind has none.
func (c *Config) NamingFor(k domain.MediaKind) naming.Scheme {
	if c != nil {
		if s, ok := c.Naming[k]; ok {
			return s
		}
	}
	if def, ok := namingDefaults[k]; ok {
		return def()
	}
	return naming.Scheme{Rename: true, Colon: naming.ColonSmart}
}

func ruleModes(t tree) map[string]string {
	out := map[string]string{}
	rules, _ := t["automation"].(tree)["rules"].(tree)
	for id, v := range rules {
		if mode, ok := v.(tree)["mode"].(string); ok {
			out[id] = mode
		}
	}
	return out
}

// Rotation is automation.rotation: which downloads hold the client's
// download slots.
type Rotation struct {
	Mode       string // off | dry-run | live
	Band       int
	ProbeShare float64
}

func rotationOf(t tree) Rotation {
	r, _ := t["automation"].(tree)["rotation"].(tree)
	return Rotation{Mode: strOf(r["mode"]), Band: intOf(r["band"]), ProbeShare: floatOf(r["probeShare"])}
}

func legacyApps(t tree) map[string]bool {
	out := map[string]bool{}
	apps, _ := t["legacy"].(tree)
	for app, v := range apps {
		on, _ := v.(tree)["enabled"].(bool)
		out[app] = on
	}
	return out
}

// NiceIndexing is automation.niceIndexing: searches gathered, answers kept.
type NiceIndexing struct {
	Enabled                        bool
	QuietFor, WaitAtMost           time.Duration
	KeepResults, RefreshSwarmAfter time.Duration
	MaxResults, SeriesResults      int
}

func niceIndexingOf(t tree) NiceIndexing {
	n, _ := t["automation"].(tree)["niceIndexing"].(tree)
	dur := func(k string) time.Duration { d, _ := n[k].(time.Duration); return d }
	return NiceIndexing{Enabled: boolOf(n["enabled"]), QuietFor: dur("quietFor"), WaitAtMost: dur("waitAtMost"),
		KeepResults: dur("keepResults"), RefreshSwarmAfter: dur("refreshSwarmAfter"),
		MaxResults: intOf(n["maxResults"]), SeriesResults: intOf(n["seriesResults"])}
}

// Import is the import section: ScanInterval is how often the root folders
// are scanned for files no item holds (0 = only on demand); WaitForStorage
// pauses downloads and holds imports while a folder they need is away.
type Import struct {
	ScanInterval   time.Duration
	WaitForStorage bool
}

// RepeatedFailures is automation.repeatedFailures: Limit failed downloads of
// one item within Window stop automatic grabs for it (0 = never).
type RepeatedFailures struct {
	Limit  int
	Window time.Duration
}

func repeatedFailuresOf(t tree) RepeatedFailures {
	r, _ := t["automation"].(tree)["repeatedFailures"].(tree)
	return RepeatedFailures{Limit: intOf(r["limit"]), Window: durOf(r["window"])}
}

// RateLearning is server.rateLearning: per-service rate-limit learning.
type RateLearning struct {
	Enabled    bool
	Headroom   float64
	ProbeEvery time.Duration
}

func rateLearningOf(server tree) RateLearning {
	t, _ := server["rateLearning"].(tree)
	var out RateLearning
	out.Enabled, _ = t["enabled"].(bool)
	out.Headroom, _ = t["headroom"].(float64)
	out.ProbeEvery, _ = t["probeEvery"].(time.Duration)
	if out.ProbeEvery == 0 {
		out.ProbeEvery = -1 // 0 in the file means never; the client reads 0 as its default
	}
	return out
}

// MCP is the mcp section.
type MCP struct {
	Enabled        bool
	Scope          string // read | write
	Tools          []string
	RateLimit      int
	AllowedOrigins []string
}

func mcpOf(t tree) MCP {
	m, _ := t["mcp"].(tree)
	out := MCP{Scope: MCPScopeRead}
	out.Enabled, _ = m["enabled"].(bool)
	if s, ok := m["scope"].(string); ok {
		out.Scope = s
	}
	if n, ok := m["rateLimit"].(int64); ok {
		out.RateLimit = int(n)
	}
	out.Tools, out.AllowedOrigins = stringList(m["tools"]), stringList(m["allowedOrigins"])
	return out
}

func stringList(v any) []string {
	list, _ := v.([]any)
	out := make([]string, 0, len(list))
	for _, x := range list {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// LegacyEnabled reports whether a compatibility API app is switched on.
func (c *Config) LegacyEnabled(app string) bool { return c != nil && c.Legacy[app] }

func str(t tree, section, key string) string {
	v, _ := t[section].(tree)[key].(string)
	return v
}

func instances(section string, t tree) map[domain.ObjectKey]Instance {
	out := map[domain.ObjectKey]Instance{}
	for key, v := range t {
		out[domain.ObjectKey(key)] = instanceOf(section, domain.ObjectKey(key), v.(tree))
	}
	return out
}

// instanceOf lifts one decoded instance entry into an Instance.
func instanceOf(section string, key domain.ObjectKey, f tree) Instance {
	inst := Instance{Section: section, Key: key, Type: f["type"].(string), Enabled: f["enabled"].(bool),
		Settings: plugin.Settings{}, Refs: map[string]string{}}
	inst.Name, _ = f["name"].(string)
	for k, fv := range f {
		if k != "type" && k != "name" && k != "enabled" {
			inst.Settings[k] = plainSetting(fv)
		}
		if s, ok := fv.(Secret); ok && s.Ref != "" {
			inst.Refs[k] = s.Ref
		}
	}
	return inst
}

// plainSetting resolves secrets, including the entries of a secret list.
func plainSetting(v any) any {
	switch x := v.(type) {
	case Secret:
		return x.Value()
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = plainSetting(e)
		}
		return out
	}
	return v
}

// Live reports whether a top-level section is hot-reloaded.
func Live(section string) bool { return !bootstrapSections[section] && section != "version" }
