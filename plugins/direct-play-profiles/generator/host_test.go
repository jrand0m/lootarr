package generator

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// host is corsarr's host model, kept current by a core test.
func host(t *testing.T) abi.HostModel {
	t.Helper()
	b, err := os.ReadFile("../testdata/host.json")
	if err != nil {
		t.Fatal(err)
	}
	var h abi.HostModel
	if err := json.Unmarshal(b, &h); err != nil {
		t.Fatal(err)
	}
	return h
}
