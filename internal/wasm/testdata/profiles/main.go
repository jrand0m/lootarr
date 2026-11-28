// Command profiles is a test profile-provider module: it declares one format
// named after the "name" setting, using the first codec the host offers.
package main

import (
	"github.com/jrand0m/corsarr/sdk/go/abi"
	"github.com/jrand0m/corsarr/sdk/go/plugin"
)

var manifest = plugin.Manifest{ID: "testprofiles", Name: "Test profiles", Version: "0.0.1", Kind: abi.KindProfiles,
	ABIVersion: abi.Version, Settings: plugin.Schema(plugin.String("name", "Name").Default("Mine"))}

type provider struct{}

func (provider) Describe() (abi.Describe, error) {
	return abi.Describe{DataVersion: "t1", Onboarding: &abi.Onboarding{Title: "Set up",
		Steps: []abi.OnboardingStep{{Title: "Name", Fields: []string{"name"}}}}}, nil
}

func (provider) Generate(r abi.GenerateRequest) (abi.Declaration, error) {
	name, _ := r.Settings["name"].(string)
	codecs := r.Host.Conditions["codec"]
	if name == "fail" || len(codecs) == 0 {
		return abi.Declaration{}, plugin.Errorf(abi.ClassConfig, "cannot generate")
	}
	return abi.Declaration{Formats: []abi.FormatDecl{{Key: "f", Name: "Plays on " + name,
		Conditions: []abi.ConditionDecl{{Kind: "codec", Values: codecs[:1]}}}}}, nil
}

func init() { plugin.ServeProfiles(provider{}) }

func main() { plugin.Main(manifest) }
