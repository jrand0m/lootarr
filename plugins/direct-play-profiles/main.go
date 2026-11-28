// Command direct-play-profiles is a profile-provider module: the owner picks
// the devices they watch on and the file sizes they want, and the module
// declares custom formats and quality profiles that only accept releases
// every chosen device plays directly. Build it with
//
//	just build plugins direct-play-profiles
//
// and check it with `corsarr plugin test <file.wasm>`.
package main

import (
	_ "embed"
	"encoding/json"

	"github.com/jrand0m/corsarr/sdk/go/abi"
	"github.com/jrand0m/corsarr/sdk/go/plugin"
)

//go:embed manifest.json
var manifestJSON []byte

// manifest is plugin.json, generated from the device data.
func manifest() plugin.Manifest {
	var m plugin.Manifest
	if err := json.Unmarshal(manifestJSON, &m); err != nil {
		panic("manifest.json: " + err.Error())
	}
	return m
}

type provider struct{}

func (provider) Describe() (abi.Describe, error) { return abi.Describe{}, nil }

func (provider) Generate(abi.GenerateRequest) (abi.Declaration, error) {
	return abi.Declaration{}, plugin.Unsupported("generate")
}

func init() { plugin.ServeProfiles(provider{}) }

func main() { plugin.Main(manifest()) }
