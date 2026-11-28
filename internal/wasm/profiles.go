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
	var d abi.Describe
	err := p.h.Call(ctx, abi.OpDescribe, struct{}{}, &d)
	return d, err
}

// Generate implements plugin.ProfileProvider.
func (p *Profiles) Generate(ctx context.Context, req abi.GenerateRequest) (json.RawMessage, error) {
	var raw json.RawMessage
	err := p.h.Call(ctx, abi.OpGenerate, req, &raw)
	return raw, err
}
