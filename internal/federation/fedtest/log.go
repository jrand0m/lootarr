package fedtest

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/jrand0m/lootarr/internal/federation/crdt"
)

// Log is every change the node holds (its own and received ones), in
// stream and counter order.
func (n *Node) Log(t *testing.T) []crdt.Delta {
	t.Helper()
	rows, err := n.Store.ChangesAfter(context.Background(), nil, nil, 1_000_000)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]crdt.Delta, len(rows))
	for i, r := range rows {
		if err := json.Unmarshal([]byte(r.Delta), &out[i]); err != nil {
			t.Fatal(err)
		}
	}
	return out
}
