//go:build !wasip1

package plugintest

import (
	"encoding/json"

	"github.com/jrand0m/corsarr/sdk/go/abi"
)

// Describe calls the module's describe operation.
func (hs *Harness) Describe() (abi.Describe, error) {
	return callFor[abi.Describe](hs, abi.OpDescribe, struct{}{})
}

// Generate calls the module's generate operation and returns its
// declaration together with the raw result bytes the host would parse.
func (hs *Harness) Generate(req abi.GenerateRequest) (abi.Declaration, []byte, error) {
	raw, err := callFor[json.RawMessage](hs, abi.OpGenerate, req)
	if err != nil {
		return abi.Declaration{}, nil, err
	}
	var d abi.Declaration
	err = json.Unmarshal(raw, &d)
	return d, raw, err
}
