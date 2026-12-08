// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package mcp

import (
	"context"
	"fmt"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation"
)

// Federation is the owner's read model of the federation
// (federation.Service; a node with federation off answers OffStatus and
// empty lists).
type Federation interface {
	Status(ctx context.Context) (federation.Status, error)
	Transfers(ctx context.Context) ([]federation.TransferView, error)
	Offers(ctx context.Context) ([]federation.OfferView, error)
}

// FederationOut is get_federation_status. It carries no peer addresses and
// no credentials.
type FederationOut struct {
	Enabled   bool              `json:"enabled"`
	Node      FederationNodeOut `json:"node"`
	Peers     []FederationPeer  `json:"peers"`
	Pending   int               `json:"pending"`   // items waiting to be applied here
	Transfers int               `json:"transfers"` // peer file transfers
	Offers    int               `json:"offers"`    // open "get from peer" offers
}

// FederationNodeOut is this node.
type FederationNodeOut struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Mode string `json:"mode"`
}

// FederationPeer is one configured peer.
type FederationPeer struct {
	ID         string              `json:"id"`
	Name       string              `json:"name"`
	Status     string              `json:"status"`
	Health     domain.HealthStatus `json:"health"`
	Lag        int                 `json:"lag"` // changes the peer has not acknowledged
	LastSyncAt *time.Time          `json:"lastSyncAt,omitempty"`
}

func (s *Service) federationTools() []Tool {
	return wiredTools(s.d.Federation != nil, Tool{Name: "get_federation_status", Title: "Federation status",
		Description: "This node and its peers: status, health, how many changes each peer lags behind and when it last synced, plus the number of items waiting to be applied, peer file transfers and open offers. Peer addresses and credentials are never shown. Read-only.",
		Input:       object(map[string]schema{}), Run: bind(s.federationStatus)})
}

// wiredTools is tools when the dependency they serve is wired, else none.
func wiredTools(wired bool, tools ...Tool) []Tool {
	if !wired {
		return nil
	}
	return tools
}

func (s *Service) federationStatus(ctx context.Context, _ struct{}) (Result, error) {
	st, err := s.d.Federation.Status(ctx)
	if err != nil {
		return Result{}, err
	}
	transfers, err := s.d.Federation.Transfers(ctx)
	if err != nil {
		return Result{}, err
	}
	offers, err := s.d.Federation.Offers(ctx)
	if err != nil {
		return Result{}, err
	}
	out := federationOut(st, len(transfers), len(offers))
	return Result{Text: federationText(out), Data: out}, nil
}

func federationOut(st federation.Status, transfers, offers int) FederationOut {
	out := FederationOut{Enabled: st.Enabled, Node: FederationNodeOut{ID: st.Node.ID, Name: st.Node.Name, Mode: st.Node.Mode},
		Peers: []FederationPeer{}, Pending: st.Pending, Transfers: transfers, Offers: offers}
	for _, p := range st.Peers {
		out.Peers = append(out.Peers, FederationPeer{ID: p.ID, Name: p.Name, Status: p.Status, Health: p.Health, Lag: p.Lag, LastSyncAt: p.LastSyncAt})
	}
	return out
}

func federationText(o FederationOut) string {
	if !o.Enabled {
		return "federation is off"
	}
	return fmt.Sprintf("federation node %s (%s): %d peers, %d pending, %d transfers, %d offers",
		o.Node.Name, o.Node.Mode, len(o.Peers), o.Pending, o.Transfers, o.Offers)
}
