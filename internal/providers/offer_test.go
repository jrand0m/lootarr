// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package providers

import (
	"context"
	"sync"
	"testing"

	"github.com/jrand0m/lootarr/sdk/go/abi"
)

func TestOfferRules(t *testing.T) {
	ob := &abi.Onboarding{Title: "Set up"}
	inst := []InstalledOffer{{ID: "dp", Onboarding: ob}, {ID: "silent"}}
	cat := []CatalogueOffer{{ID: "dp"}, {ID: "other"}}
	cases := []struct {
		name                   string
		inst                   []InstalledOffer
		cat                    []CatalogueOffer
		uiInstall, offered     bool
		show, empty            bool
		nInstalled, nCatalogue int
	}{
		{"installed", inst, cat, true, false, true, true, 1, 1},
		{"shown once", inst, nil, false, true, false, true, 1, 0},
		{"catalogue only", nil, cat, true, false, true, true, 0, 2},
		{"locked and absent", nil, cat, false, false, false, false, 0, 0},
		{"no onboarding", []InstalledOffer{{ID: "silent"}}, nil, true, false, false, false, 0, 0},
	}
	for _, c := range cases {
		v := Offer(c.inst, c.cat, c.uiInstall, c.offered)
		if v.Show != c.show || v.ShowOnEmpty != c.empty || len(v.Installed) != c.nInstalled || len(v.Catalogue) != c.nCatalogue {
			t.Errorf("%s: %+v", c.name, v)
		}
	}
}

type memPrefs struct {
	mu sync.Mutex
	m  map[string]string
}

func (p *memPrefs) Get(_ context.Context, k string) (string, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	v, ok := p.m[k]
	return v, ok, nil
}

func (p *memPrefs) Set(_ context.Context, k, v string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.m[k] = v
	return nil
}

func TestServiceOfferAndDismiss(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	prefs := &memPrefs{m: map[string]string{}}
	e.svc.d.Prefs = prefs
	e.svc.d.UIInstall = func() bool { return true }
	e.svc.d.Catalogue = func(context.Context) []CatalogueOffer { return []CatalogueOffer{{ID: "another", Name: "Another"}} }
	v := e.svc.Offer(ctx)
	if !v.Show || len(v.Installed) != 1 || v.Installed[0].Onboarding == nil || len(v.Catalogue) != 1 || len(v.Installed[0].Schema.Fields) == 0 {
		t.Fatalf("%+v", v)
	}
	do := serve(t, e)
	if code, _ := do("POST", "/api/v1/onboarding/providers/dismiss", ""); code != 204 {
		t.Fatalf("dismiss %d", code)
	}
	if code, body := do("GET", "/api/v1/onboarding/providers", ""); code != 200 || body["show"] != false || body["showOnEmpty"] != true {
		t.Fatalf("after dismiss %d %v", code, body)
	}
	e.mods.mods[0].Active = false
	if v := e.svc.Offer(ctx); len(v.Installed) != 0 {
		t.Fatal("inactive provider offered")
	}
	e.svc.d.Prefs = nil
	if err := e.svc.Dismiss(ctx); err != nil {
		t.Fatal(err)
	}
}
