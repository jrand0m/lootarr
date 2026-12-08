// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package providers runs profile-provider modules: it builds the host model
// a module generates against, parses and validates the declaration it
// returns into custom format and profile documents under namespaced keys,
// plans the changes against what the provider manages today, and applies
// them through the profile service, the one writer of formats and profiles.
package providers

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"

	"github.com/jrand0m/lootarr/internal/decide"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// ModelVersion is the version of the host model's shape.
const ModelVersion = 1

// Declaration limits.
var Limits = abi.HostLimits{Formats: 64, Profiles: 32, ConditionsPerFormat: 40, ExplainLines: 200}

// valueKinds are the value condition kinds a provider may use; languages,
// indexer flags, release types and ranges say nothing about playback.
var valueKinds = []decide.ConditionKind{decide.CondSource, decide.CondResolution, decide.CondModifier, decide.CondCodec,
	decide.CondAudio, decide.CondChannels, decide.CondHDR, decide.CondContainer, decide.CondBitDepth, decide.CondDVFallback}

// regexKinds are the pattern condition kinds a provider may use.
var regexKinds = []decide.ConditionKind{decide.CondTitle}

// HostModel describes what this lootarr supports, for the generate request.
func HostModel() abi.HostModel {
	conds := map[string][]string{}
	for _, k := range valueKinds {
		info, _ := decide.KindInfoOf(k)
		for _, c := range info.Values {
			conds[string(k)] = append(conds[string(k)], c.Value)
		}
	}
	for _, k := range regexKinds {
		conds[abi.ConditionRegex] = append(conds[abi.ConditionRegex], string(k))
	}
	var qs []abi.HostQuality
	for _, q := range decide.Ladder() {
		if !decide.BelowFloor(q.ID) {
			qs = append(qs, abi.HostQuality{ID: string(q.ID), Resolution: int(q.Tier), Source: string(q.Source)})
		}
	}
	return abi.HostModel{Model: ModelVersion, Conditions: conds, Qualities: qs, SizeUnit: "MB/min", Limits: Limits}
}

// HostHash fingerprints a host model; a lootarr upgrade that changes the
// model changes the hash.
func HostHash(h abi.HostModel) string { return hashJSON(h) }

func hashJSON(v any) string {
	b, _ := json.Marshal(v) // plain data: maps marshal with sorted keys
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// hostValues is the closed value set of a value kind, or the regex kinds.
func hostValues(h abi.HostModel, kind string) []string { return h.Conditions[kind] }

func isRegexKind(h abi.HostModel, kind string) bool {
	return slices.Contains(h.Conditions[abi.ConditionRegex], kind)
}
