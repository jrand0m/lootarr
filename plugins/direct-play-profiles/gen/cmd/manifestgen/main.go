// Command manifestgen writes manifest.json from the device data (run by go
// generate in the module directory).
package main

import (
	"fmt"
	"os"

	"github.com/jrand0m/corsarr/plugins/direct-play-profiles/catalogue"
	"github.com/jrand0m/corsarr/plugins/direct-play-profiles/gen"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "manifestgen:", err)
		os.Exit(1)
	}
}

func run() error {
	devices, err := os.ReadFile("data/devices.json")
	if err != nil {
		return err
	}
	cat, err := catalogue.Decode(devices)
	if err != nil {
		return err
	}
	tb, err := os.ReadFile("data/tiers.json")
	if err != nil {
		return err
	}
	tiers, err := catalogue.DecodeTiers(tb)
	if err != nil {
		return err
	}
	out, err := gen.JSON(gen.Build(cat, tiers))
	if err != nil {
		return err
	}
	return os.WriteFile("manifest.json", out, 0o644)
}
