package conformance

import (
	"bytes"
	"fmt"

	"github.com/jrand0m/corsarr/internal/plugin"
	"github.com/jrand0m/corsarr/internal/plugin/schema"
	"github.com/jrand0m/corsarr/internal/providers"
	"github.com/jrand0m/corsarr/sdk/go/abi"
)

// Profiles checks a profile provider: describe is well formed and names
// existing settings, generate on the schema defaults returns a declaration
// the host accepts, and two calls with the same input answer the same bytes.
func Profiles(t T, p plugin.ProfileProvider, moduleID string, s abi.Schema) {
	t.Helper()
	d, err := p.Describe(ctx(t))
	must(t, "Describe", err)
	for _, e := range providers.CheckDescribe(d, s) {
		t.Errorf("describe %s", e)
	}
	req := abi.GenerateRequest{Settings: schema.ModuleValues(s, nil), Host: providers.HostModel()}
	first, err := p.Generate(ctx(t), req)
	must(t, "Generate", err)
	if _, errs := providers.Parse(first, req.Host, moduleID); len(errs) > 0 {
		t.Errorf("declaration on the default settings is refused: %s", summarise(errs))
	}
	again, err := p.Generate(ctx(t), req)
	must(t, "Generate (again)", err)
	if !bytes.Equal(first, again) {
		t.Error("generate is not deterministic: the same input gave different declarations")
	}
}

func summarise(errs []providers.PathError) string {
	if len(errs) > 3 {
		return fmt.Sprintf("%v and %d more", errs[:3], len(errs)-3)
	}
	return fmt.Sprint(errs)
}
