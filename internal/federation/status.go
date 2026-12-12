// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strconv"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/store"
)

// The read model of the federation for the owner: this node, its peers,
// recent changes, transfers and offers.

// Status is the federation at a glance.
type Status struct {
	Enabled          bool         `json:"enabled"`
	Node             NodeStatus   `json:"node"`
	Peers            []PeerStatus `json:"peers"`
	Pending          int          `json:"pending"` // items waiting to be applied here
	CompactionHeldBy []string     `json:"compactionHeldBy"`
}

// NodeStatus is this node.
type NodeStatus struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Mode     string `json:"mode"`
	Protocol string `json:"protocol"`
}

// PeerStatus is one configured peer.
type PeerStatus struct {
	ID         string              `json:"id"`
	Name       string              `json:"name"`
	URL        string              `json:"url"`
	Kinds      []domain.MediaKind  `json:"kinds"`
	Status     string              `json:"status"` // idle | syncing | backing_off | paused | forgotten
	Health     domain.HealthStatus `json:"health"`
	LastSyncAt *time.Time          `json:"lastSyncAt,omitempty"`
	Lag        int                 `json:"lag"` // changes the peer has not acknowledged
	Mode       string              `json:"mode"`
	Protocol   string              `json:"protocol"`
	Paused     string              `json:"paused"`
	Forgotten  bool                `json:"forgotten"`
	Fallback   FallbackStatus      `json:"fallback"`
}

// FallbackStatus is when downloads are fetched from a peer instead.
type FallbackStatus struct {
	Stalled       string `json:"stalled"`
	NotFound      string `json:"notFound"`
	Held          string `json:"held"`
	AfterMisses   int    `json:"afterMisses"`
	DownloadLimit int64  `json:"downloadLimit"`
	Window        string `json:"window"`
}

// Peer states.
const (
	peerIdle       = "idle"
	peerSyncing    = "syncing"
	peerBackingOff = "backing_off"
	peerPaused     = "paused"
	peerForgotten  = "forgotten"
)

// OffStatus is the status while the federation is off.
func OffStatus(cfg config.Federation) Status {
	return Status{Node: NodeStatus{ID: cfg.Node.ID, Name: cfg.Node.Name, Mode: cfg.Mode, Protocol: Protocol},
		Peers: []PeerStatus{}, CompactionHeldBy: []string{}}
}

// Status reads the federation's state.
func (s *Service) Status(ctx context.Context) (Status, error) {
	cfg := s.d.Config()
	out := OffStatus(cfg)
	out.Enabled, out.Node.ID, out.Node.Mode = true, s.node.id, string(s.node.mode)
	rows, err := s.peerRows(ctx)
	if err != nil {
		return out, err
	}
	for _, id := range slices.Sorted(maps.Keys(cfg.Peers)) {
		p, err := s.peerStatus(ctx, cfg.Peers[id], rows[id])
		if err != nil {
			return out, err
		}
		out.Peers = append(out.Peers, p)
	}
	if out.CompactionHeldBy, err = s.compactionHolders(ctx); err != nil {
		return out, err
	}
	out.Pending, err = s.pendingCount(ctx)
	return out, err
}

func (s *Service) peerRows(ctx context.Context) (map[string]store.FedPeer, error) {
	rows, err := s.d.Store.Peers(ctx)
	out := map[string]store.FedPeer{}
	for _, r := range rows {
		out[r.NodeID] = r
	}
	return out, err
}

func (s *Service) peerStatus(ctx context.Context, p config.FederationPeer, row store.FedPeer) (PeerStatus, error) {
	f := p.Fallback
	out := PeerStatus{ID: p.ID, Name: p.Name, URL: p.URL, Kinds: p.Kinds, Status: s.runState(p.ID, row),
		Health: s.peerHealth(p.ID, row), LastSyncAt: row.LastSyncAt, Mode: row.Mode, Protocol: row.Protocol,
		Paused: row.Paused, Forgotten: row.Forgotten,
		Fallback: FallbackStatus{Stalled: f.Stalled, NotFound: f.NotFound, Held: f.Held, AfterMisses: f.AfterMisses, DownloadLimit: f.DownloadLimit, Window: f.Window}}
	if out.Kinds == nil {
		out.Kinds = []domain.MediaKind{}
	}
	var err error
	out.Lag, err = s.lag(ctx, p.ID)
	return out, err
}

// lag is how many logged changes of the kinds shared with peer it is not
// known to hold.
func (s *Service) lag(ctx context.Context, peer string) (int, error) {
	kinds := s.sharedWith(peer)
	floor, _, ferr := s.unsentFloor(ctx, peer, kinds)
	n, err := s.d.Store.CountChangesAfter(ctx, storedVector(floor), kinds)
	return n, errors.Join(ferr, err)
}

// runState is what the node is doing with a peer.
func (s *Service) runState(peer string, row store.FedPeer) string {
	s.timersMu.Lock()
	st := s.peerState(peer)
	syncing, failing := st.syncing, st.failures > 0
	s.timersMu.Unlock()
	switch {
	case row.Forgotten:
		return peerForgotten
	case row.Paused != "":
		return peerPaused
	case syncing:
		return peerSyncing
	case failing:
		return peerBackingOff
	}
	return peerIdle
}

// setSyncing marks a round with peer in flight or done.
func (s *Service) setSyncing(peer string, on bool) {
	s.timersMu.Lock()
	defer s.timersMu.Unlock()
	s.peerState(peer).syncing = on
}

// healthReader is a health registry that can be read back.
type healthReader interface {
	Get(ref domain.IntegrationRef) (domain.IntegrationHealth, bool)
}

// peerHealth is the peer's health record's status; a peer without one is
// fine once it synced, degraded until then.
func (s *Service) peerHealth(peer string, row store.FedPeer) domain.HealthStatus {
	if r, ok := s.d.Health.(healthReader); ok {
		if h, ok := r.Get(PeerRef(peer)); ok {
			return h.Status
		}
	}
	if row.LastSyncAt != nil {
		return domain.HealthOK
	}
	return domain.HealthDegraded
}

// compactionHolders lists the peers whose acknowledgements are behind this
// node for a kind they share: they keep tombstones and the log from being
// compacted.
func (s *Service) compactionHolders(ctx context.Context) ([]string, error) {
	seen, acked, err := s.acknowledged(ctx)
	out := []string{}
	for _, a := range acked {
		if behind(a.vector, seen) {
			out = append(out, a.peer)
		}
	}
	return out, err
}

func behind(acked, seen crdt.VersionVector) bool {
	for st, n := range seen {
		if acked[st] < n {
			return true
		}
	}
	return false
}

// waiting reports an item the library could not take yet.
func waiting(o store.FedObserved) bool {
	return o.ApplyError != "" || o.Pending != "{}"
}

func (s *Service) pendingCount(ctx context.Context) (int, error) {
	rows, err := s.d.Store.ObservedAll(ctx)
	n := 0
	for _, o := range rows {
		if waiting(o) {
			n++
		}
	}
	return n, err
}

// ── recent changes ──────────────────────────────────────────────────────────

// ChangeView is one logged change.
type ChangeView struct {
	At         time.Time        `json:"at"`
	Origin     string           `json:"origin"`
	OriginName string           `json:"originName"`
	Kind       domain.MediaKind `json:"kind"`
	ItemKey    string           `json:"itemKey"`
	Title      string           `json:"title"`
	Op         string           `json:"op"`      // add | remove | edit (settings) | update (download hint)
	Applied    bool             `json:"applied"` // the change is reflected in this library
}

// ChangePage is a page of changes, newest first.
type ChangePage struct {
	Items []ChangeView `json:"items"`
	Next  string       `json:"next,omitempty"`
}

// ErrBadCursor rejects a cursor that is not one Changes returned.
var ErrBadCursor = errors.New("malformed cursor")

// Changes lists logged changes newest first, limit at a time, from cursor.
func (s *Service) Changes(ctx context.Context, cursor string, limit int) (ChangePage, error) {
	offset, err := parseCursor(cursor)
	if err != nil {
		return ChangePage{}, err
	}
	rows, err := s.d.Store.RecentChanges(ctx, offset, limit+1)
	if err != nil {
		return ChangePage{}, err
	}
	out := ChangePage{Items: []ChangeView{}}
	if len(rows) > limit {
		rows, out.Next = rows[:limit], strconv.Itoa(offset+limit)
	}
	for _, r := range rows {
		v, err := s.changeView(ctx, r)
		if err != nil {
			return ChangePage{}, err
		}
		out.Items = append(out.Items, v)
	}
	return out, nil
}

func parseCursor(cursor string) (int, error) {
	if cursor == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(cursor)
	if err != nil || n < 0 {
		return 0, ErrBadCursor
	}
	return n, nil
}

func (s *Service) changeView(ctx context.Context, r store.FedChange) (ChangeView, error) {
	var d crdt.Delta
	if err := json.Unmarshal([]byte(r.Delta), &d); err != nil {
		return ChangeView{}, err
	}
	title, inLibrary, err := s.describe(ctx, d.Item.Key)
	node := crdt.NodeOf(r.Origin)
	return ChangeView{At: r.ReceivedAt, Origin: node, OriginName: s.nodeName(node), Kind: d.Item.Key.Kind(),
		ItemKey: r.ItemKey, Title: title, Op: opOf(d.Item), Applied: r.Origin == s.node.origin || inLibrary}, err
}

// opOf names what a change does.
func opOf(it crdt.Item) string {
	switch {
	case len(it.Adds) > 0:
		return "add"
	case len(it.Removed) > 0:
		return "remove"
	case len(it.Fields) > 0:
		return "edit"
	}
	return "update"
}

// describe is an item's title (its key when it is not in this library)
// and whether the library holds it with nothing waiting. An item never
// observed reads as a row without a library id.
func (s *Service) describe(ctx context.Context, key crdt.ItemKey) (string, bool, error) {
	o, _, err := s.d.Store.Observed(ctx, key.String())
	if err != nil || o.LocalID == 0 {
		return key.String(), false, err
	}
	title, err := s.libraryTitle(ctx, key.Kind(), o.LocalID)
	if err != nil || title == "" {
		title = key.String()
	}
	return title, !waiting(o), nil
}

func (s *Service) libraryTitle(ctx context.Context, kind domain.MediaKind, id int64) (string, error) {
	switch {
	case kind == domain.KindMovie && s.d.Movies != nil:
		m, err := s.d.Movies.Get(ctx, id)
		return m.Title, err
	case kind == domain.KindTV && s.d.TV != nil:
		t, err := s.d.TV.Series(ctx, id)
		return t.Title, err
	case kind == domain.KindMusic && s.d.Music != nil:
		a, err := s.d.Music.Artist(ctx, id)
		return a.Name, err
	}
	return "", errGone
}

// title is an item key's title.
func (s *Service) title(ctx context.Context, key string) (string, error) {
	k, err := crdt.ParseItemKey(key)
	if err != nil {
		return key, nil
	}
	t, _, err := s.describe(ctx, k)
	return t, err
}

// ── transfers and offers ────────────────────────────────────────────────────

// TransferView is one peer transfer.
type TransferView struct {
	DownloadID int64  `json:"downloadId"`
	ItemKey    string `json:"itemKey"`
	Title      string `json:"title"`
	Peer       string `json:"peer"`
	State      string `json:"state"`
	Size       int64  `json:"size"`
	Done       int64  `json:"done"`
	Rate       int64  `json:"rate"` // bytes/s since it started
	Error      string `json:"error,omitempty"`
}

// transferStates are every state a transfer can be in.
var transferStates = []string{"queued", "downloading", "stalled", "completed", "failed"}

// Transfers lists the peer transfers, oldest first.
func (s *Service) Transfers(ctx context.Context) ([]TransferView, error) {
	rows, err := s.d.Store.TransfersIn(ctx, transferStates...)
	out := []TransferView{}
	for _, t := range rows {
		title, terr := s.title(ctx, t.ItemKey)
		if terr != nil {
			return nil, terr
		}
		out = append(out, TransferView{DownloadID: t.ID, ItemKey: t.ItemKey, Title: title, Peer: t.Peer, State: t.State,
			Size: t.Size, Done: t.Done, Rate: rateOf(t), Error: t.Error})
	}
	return out, err
}

// rateOf is a running transfer's average rate.
func rateOf(t store.FedTransfer) int64 {
	secs := int64(t.UpdatedAt.Sub(t.CreatedAt) / time.Second)
	if t.State != "downloading" || secs <= 0 {
		return 0
	}
	return t.Done / secs
}

// OfferView is one "get from peer" offer.
type OfferView struct {
	ItemKey   string    `json:"itemKey"`
	Unit      string    `json:"unit"`
	Title     string    `json:"title"`
	Peer      string    `json:"peer"`
	Reason    string    `json:"reason"` // stalled | not-found
	Quality   string    `json:"quality,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

// Offers lists the open offers.
func (s *Service) Offers(ctx context.Context) ([]OfferView, error) {
	rows, err := s.d.Store.AllOffers(ctx)
	out := []OfferView{}
	for _, o := range rows {
		title, terr := s.title(ctx, o.ItemKey)
		if terr != nil {
			return nil, terr
		}
		out = append(out, OfferView{ItemKey: o.ItemKey, Unit: o.Unit, Title: title, Peer: o.Peer, Reason: o.Reason,
			Quality: o.Quality, CreatedAt: o.CreatedAt})
	}
	return out, err
}
