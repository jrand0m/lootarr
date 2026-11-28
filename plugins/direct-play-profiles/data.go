package main

import (
	_ "embed"
	"fmt"
	"sync"

	"github.com/jrand0m/lootarr/plugins/direct-play-profiles/catalogue"
)

//go:embed data/devices.json
var devicesJSON []byte

//go:embed data/tiers.json
var tiersJSON []byte

// loaded is the embedded data, decoded and checked once.
var loaded = sync.OnceValues(func() (data, error) { return load(devicesJSON, tiersJSON) })

type data struct {
	cat   catalogue.Catalogue
	tiers catalogue.Tiers
}

func load(devices, tiers []byte) (data, error) {
	cat, err := catalogue.Decode(devices)
	if err != nil {
		return data{}, err
	}
	if errs := catalogue.Check(cat); len(errs) > 0 {
		return data{}, fmt.Errorf("devices: %d problems, first: %w", len(errs), errs[0])
	}
	t, err := catalogue.DecodeTiers(tiers)
	if err != nil {
		return data{}, err
	}
	if errs := catalogue.CheckTiers(t); len(errs) > 0 {
		return data{}, fmt.Errorf("tiers: %w", errs[0])
	}
	return data{cat: cat, tiers: t}, nil
}
