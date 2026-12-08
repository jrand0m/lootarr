// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package mcp

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation"
)

type fakeFederation struct {
	st        federation.Status
	transfers []federation.TransferView
	offers    []federation.OfferView
	err       error
}

func (f fakeFederation) Status(context.Context) (federation.Status, error) { return f.st, f.err }
func (f fakeFederation) Transfers(context.Context) ([]federation.TransferView, error) {
	return f.transfers, f.err
}
func (f fakeFederation) Offers(context.Context) ([]federation.OfferView, error) {
	return f.offers, f.err
}

func TestGetFederationStatus(t *testing.T) {
	at := time.Date(2026, 3, 9, 8, 0, 0, 0, time.UTC)
	h := newHarness(t)
	*h.fed = fakeFederation{
		st: federation.Status{Enabled: true, Pending: 2,
			Node: federation.NodeStatus{ID: "n1", Name: "Home", Mode: "observed-remove"},
			Peers: []federation.PeerStatus{{ID: "p1", Name: "Cabin", URL: "https://user:hunter2@cabin.example/", Status: "idle",
				Health: domain.HealthOK, LastSyncAt: &at, Lag: 3, Kinds: []domain.MediaKind{domain.KindMovie}}}},
		transfers: []federation.TransferView{{DownloadID: 1}, {DownloadID: 2}},
		offers:    []federation.OfferView{{ItemKey: "movie:tmdb:1"}},
	}
	out := h.ok(t, "get_federation_status", map[string]any{}, "Home", "Cabin", "1 peers")
	if strings.Contains(out.Text+fmt.Sprint(out.Data), "hunter2") || strings.Contains(fmt.Sprint(out.Data), "cabin.example") {
		t.Fatalf("peer address leaked: %v", out.Data)
	}
	if out.Data["pending"] != float64(2) || out.Data["transfers"] != float64(2) || out.Data["offers"] != float64(1) {
		t.Fatalf("counts %v", out.Data)
	}
	if tool := h.s.byName["get_federation_status"]; tool.Write || tool.Destructive {
		t.Fatal("get_federation_status must be read-only")
	}
}

func TestGetFederationStatusOffAndErrors(t *testing.T) {
	h := newHarness(t)
	*h.fed = fakeFederation{st: federation.OffStatus(config.Federation{Node: config.FederationNode{Name: "Home"}})}
	out := h.ok(t, "get_federation_status", map[string]any{}, "off")
	if out.Data["enabled"] != false {
		t.Fatalf("%v", out.Data)
	}
	*h.fed = fakeFederation{err: errors.New("boom")}
	h.fails(t, "get_federation_status", map[string]any{}, "boom")
	if New(Deps{Config: h.cfg.Load}).byName["get_federation_status"] != nil {
		t.Fatal("no federation, no tool")
	}
}

func TestFederationStatusTextSaysOffOnlyWhileTheFederationIsOff(t *testing.T) {
	h := newHarness(t)
	*h.fed = fakeFederation{st: federation.OffStatus(config.Federation{Node: config.FederationNode{Name: "Home"}})}
	if out := h.ok(t, "get_federation_status", map[string]any{}); out.Text != "federation is off" {
		t.Fatalf("%q", out.Text)
	}
	*h.fed = fakeFederation{st: federation.Status{Enabled: true, Node: federation.NodeStatus{Name: "Home", Mode: "grow-only"}}}
	if out := h.ok(t, "get_federation_status", map[string]any{}); out.Text != "federation node Home (grow-only): 0 peers, 0 pending, 0 transfers, 0 offers" {
		t.Fatalf("%q", out.Text)
	}
}

func TestBackgroundWorkRunsOnTheRunnerThePlatformGives(t *testing.T) {
	var ran bool
	New(Deps{Go: func(fn func(context.Context)) { ran = true; fn(context.Background()) }}).d.Go(func(context.Context) {})
	if !ran {
		t.Fatal("the given runner was replaced")
	}
	done := make(chan struct{})
	New(Deps{}).d.Go(func(context.Context) { close(done) })
	<-done
}
