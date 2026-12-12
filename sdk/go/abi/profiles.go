// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package abi

// KindProfiles is the profile-provider extension point: a module that, given
// its settings and the host's model of conditions and qualities, declares a
// set of custom formats and quality profiles for the host to keep in sync.
const KindProfiles = "profiles"

// Profile-provider operations (both required).
const (
	OpDescribe = "describe"
	OpGenerate = "generate"
)

// ProfilesRequired are the operations every profile-provider module must answer.
var ProfilesRequired = []string{OpDescribe, OpGenerate}

// Describe answers OpDescribe: the data version and, optionally, the
// onboarding steps the host renders before its own preview step.
type Describe struct {
	DataVersion string      `json:"dataVersion,omitempty"`
	Onboarding  *Onboarding `json:"onboarding,omitempty"`
}

// Onboarding is a short guided setup built from settings fields.
type Onboarding struct {
	Title       string           `json:"title"`
	Description string           `json:"description,omitempty"`
	Steps       []OnboardingStep `json:"steps"`
}

// OnboardingStep shows a few settings fields under a title.
type OnboardingStep struct {
	Title       string   `json:"title"`
	Description string   `json:"description,omitempty"`
	Fields      []string `json:"fields"`
}

// GenerateRequest asks for a declaration: the provider's validated settings
// and the host model the declaration must stay within.
type GenerateRequest struct {
	Settings map[string]any `json:"settings"`
	Host     HostModel      `json:"host"`
}

// ConditionRegex is the key of HostModel.Conditions listing the condition
// kinds that take a regular expression instead of values.
const ConditionRegex = "regex"

// HostModel is what the host supports: condition kinds with their closed
// value lists (plus "regex": the pattern kinds), the video qualities, the
// size unit and the declaration limits.
type HostModel struct {
	Model      int                 `json:"model"`
	Conditions map[string][]string `json:"conditions"`
	Qualities  []HostQuality       `json:"qualities"`
	SizeUnit   string              `json:"sizeUnit"`
	Limits     HostLimits          `json:"limits"`
}

// HostQuality is one quality of the host's video ladder.
type HostQuality struct {
	ID         string `json:"id"`
	Resolution int    `json:"resolution"`
	Source     string `json:"source"`
}

// HostLimits bound one declaration.
type HostLimits struct {
	Formats             int `json:"formats"`
	Profiles            int `json:"profiles"`
	ConditionsPerFormat int `json:"conditionsPerFormat"`
	ExplainLines        int `json:"explainLines"`
}

// Declaration is the result of OpGenerate: formats and profiles under local
// keys, plus plain-text summary, warnings and explanation.
type Declaration struct {
	Formats  []FormatDecl  `json:"formats"`
	Profiles []ProfileDecl `json:"profiles"`
	Summary  []string      `json:"summary,omitempty"`
	Warnings []Warning     `json:"warnings,omitempty"`
	Explain  []Section     `json:"explain,omitempty"`
}

// FormatDecl is one custom format.
type FormatDecl struct {
	Key        string          `json:"key"`
	Name       string          `json:"name"`
	Conditions []ConditionDecl `json:"conditions"`
}

// ConditionDecl is one condition: values for a value kind, a pattern for a
// regex kind; negate turns it around, required makes it mandatory.
type ConditionDecl struct {
	Kind     string   `json:"kind"`
	Values   []string `json:"values,omitempty"`
	Pattern  string   `json:"pattern,omitempty"`
	Min      float64  `json:"min,omitempty"`
	Max      float64  `json:"max,omitempty"`
	Negate   bool     `json:"negate,omitempty"`
	Required bool     `json:"required,omitempty"`
}

// ProfileDecl is one quality profile. Cutoff names a group or a quality id;
// scores may only name formats of the same declaration.
type ProfileDecl struct {
	Key         string      `json:"key"`
	Name        string      `json:"name"`
	Kinds       []string    `json:"kinds"`
	Groups      []GroupDecl `json:"groups"`
	Cutoff      string      `json:"cutoff"`
	Upgrades    bool        `json:"upgrades"`
	Scores      []ScoreDecl `json:"scores,omitempty"`
	MinScore    int         `json:"minScore"`
	CutoffScore int         `json:"cutoffScore"`
	Step        int         `json:"step,omitempty"`
	Sizes       []SizeDecl  `json:"sizes,omitempty"`
	// Ceilings caps one movie and one episode in GB (a season pack is
	// judged per episode); hosts without them ignore the field.
	Ceilings *CeilingsDecl `json:"ceilings,omitempty"`
}

// CeilingsDecl is a profile's per-item size limit in GB; 0 means none.
type CeilingsDecl struct {
	Movie   float64 `json:"movie,omitempty"`
	Episode float64 `json:"episode,omitempty"`
}

// GroupDecl is one rank of a profile's ladder.
type GroupDecl struct {
	Name      string   `json:"name,omitempty"`
	Qualities []string `json:"qualities"`
}

// ScoreDecl scores one declared format; reject turns a match into a refusal.
type ScoreDecl struct {
	Format string `json:"format"`
	Score  int    `json:"score"`
	Reject bool   `json:"reject,omitempty"`
}

// SizeDecl is a size limit for one quality, in the host's size unit.
type SizeDecl struct {
	Quality   string  `json:"quality"`
	Min       float64 `json:"min"`
	Preferred float64 `json:"preferred,omitempty"`
	Max       float64 `json:"max"`
}

// Warning is a coded plain-text notice shown with the preview.
type Warning struct {
	Code string `json:"code"`
	Text string `json:"text"`
}

// Warning codes: a closed set; the host shows any other code as WarnNotice.
const (
	WarnEmptyIntersection        = "emptyIntersection"
	WarnLimitingDevice           = "limitingDevice"
	WarnTierCapped               = "tierCapped"
	WarnTierMerged               = "tierMerged"
	WarnRetiredDevice            = "retiredDevice"
	WarnNotCheckedBeforeDownload = "notCheckedBeforeDownload"
	WarnQualityMissing           = "qualityMissing"
	WarnNotice                   = "notice"
)

// WarningCodes lists every known warning code.
var WarningCodes = []string{WarnEmptyIntersection, WarnLimitingDevice, WarnTierCapped, WarnTierMerged,
	WarnRetiredDevice, WarnNotCheckedBeforeDownload, WarnQualityMissing, WarnNotice}

// Section is a titled block of explanation lines.
type Section struct {
	Title string   `json:"title"`
	Lines []string `json:"lines"`
}
