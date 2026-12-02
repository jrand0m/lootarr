package federation

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/store"
)

// ErrNodeChanged says the configured node id differs from the one this
// database was first enabled with; the id is permanent.
var ErrNodeChanged = errors.New("federation node id changed")

// identity is this node as stored: its permanent id, its membership mode,
// the stamp of its first enable (its join) and its clock.
type identity struct {
	id    string
	mode  crdt.Mode
	join  crdt.HLC
	clock *crdt.Clock
}

// openNode loads this node's identity, creating it on the first enable. A
// configured id that differs from the stored one is refused; the stored
// mode follows the configuration.
func openNode(ctx context.Context, repo store.Federation, cfg config.Federation, now func() time.Time) (identity, error) {
	mode, err := crdt.ParseMode(cfg.Mode)
	if err != nil {
		return identity{}, err
	}
	wall := func() int64 { return now().UnixMilli() }
	row, ok, err := repo.Node(ctx)
	if err != nil {
		return identity{}, err
	}
	if !ok {
		return firstEnable(ctx, repo, cfg.Node.ID, mode, now(), wall)
	}
	if row.NodeID != cfg.Node.ID {
		return identity{}, fmt.Errorf("%w: this database belongs to node %q, the configuration names %q; restore federation.node.id to %q",
			ErrNodeChanged, row.NodeID, cfg.Node.ID, row.NodeID)
	}
	return resume(ctx, repo, row, mode, wall)
}

func firstEnable(ctx context.Context, repo store.Federation, node string, mode crdt.Mode, at time.Time, wall func() int64) (identity, error) {
	id := identity{id: node, mode: mode, clock: crdt.NewClock(node, crdt.HLC{}, wall)}
	id.join = id.clock.Tick()
	return id, repo.SaveNode(ctx, store.FedNode{NodeID: node, Mode: string(mode), HLC: id.join.String(),
		JoinStamp: id.join.String(), EnabledAt: at})
}

func resume(ctx context.Context, repo store.Federation, row store.FedNode, mode crdt.Mode, wall func() int64) (identity, error) {
	last, err := crdt.ParseHLC(row.HLC)
	if err != nil {
		return identity{}, err
	}
	join, err := crdt.ParseHLC(row.JoinStamp)
	if err != nil {
		return identity{}, err
	}
	id := identity{id: row.NodeID, mode: mode, join: join, clock: crdt.NewClock(row.NodeID, last, wall)}
	return id, id.save(ctx, repo)
}

// save stores the mode and the last stamp issued, so a restart never issues
// a smaller one.
func (id identity) save(ctx context.Context, repo store.Federation) error {
	return repo.SaveNode(ctx, store.FedNode{NodeID: id.id, Mode: string(id.mode), HLC: id.clock.Last().String(),
		JoinStamp: id.join.String()})
}
