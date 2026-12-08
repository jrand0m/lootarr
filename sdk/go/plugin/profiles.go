// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package plugin

import "github.com/jrand0m/lootarr/sdk/go/abi"

// ProfileProvider is what a profile-provider module implements: Describe
// answers once per call with the data version and onboarding steps,
// Generate turns settings and the host model into a declaration. Both
// should be pure: the same input gives the same output.
type ProfileProvider interface {
	Describe() (abi.Describe, error)
	Generate(req abi.GenerateRequest) (abi.Declaration, error)
}

// ServeProfiles registers p as the module's profile provider; call it from
// init.
func ServeProfiles(p ProfileProvider) {
	SetKind(abi.KindProfiles)
	Op(abi.OpDescribe, func(Empty) (abi.Describe, error) { return p.Describe() })
	Op(abi.OpGenerate, func(r abi.GenerateRequest) (abi.Declaration, error) { return p.Generate(r) })
}
