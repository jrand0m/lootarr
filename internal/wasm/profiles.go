// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package wasm

import (
	"context"
	"encoding/json"

	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// Profiles makes a profile-provider module look like a built-in provider.
type Profiles struct{ h *Handle }

var _ plugin.ProfileProvider = (*Profiles)(nil)

// ModuleHandle implements Handled.
func (p *Profiles) ModuleHandle() *Handle { return p.h }

// Close drains the instance.
func (p *Profiles) Close() error { return p.h.Close() }

// Describe implements plugin.ProfileProvider.
func (p *Profiles) Describe(ctx context.Context) (abi.Describe, error) {
	return callFor[abi.Describe](ctx, p.h, abi.OpDescribe, struct{}{})
}

// Generate implements plugin.ProfileProvider.
func (p *Profiles) Generate(ctx context.Context, req abi.GenerateRequest) (json.RawMessage, error) {
	return callFor[json.RawMessage](ctx, p.h, abi.OpGenerate, req)
}
