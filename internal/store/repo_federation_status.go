package store

import "context"

// CountChangesAfter counts the logged deltas above the vector (a missing
// stream counts as 0), restricted to kinds (empty: all): what a peer with
// that vector lacks.
func (f Federation) CountChangesAfter(ctx context.Context, v FedVector, kinds []string) (int, error) {
	streams, err := f.logStreams(ctx, kinds)
	if err != nil {
		return 0, err
	}
	total := 0
	for _, st := range streams {
		var n int
		if err := f.s.R().QueryRowContext(ctx, "SELECT count(*) FROM fed_changes WHERE origin = ? AND kind = ? AND counter > ?",
			st.Origin, st.Kind, int64(v[st])).Scan(&n); err != nil {
			return 0, err
		}
		total += n
	}
	return total, nil
}

// RecentChanges lists logged deltas newest first, skipping offset rows.
func (f Federation) RecentChanges(ctx context.Context, offset, limit int) ([]FedChange, error) {
	rows, err := f.s.R().QueryContext(ctx, "SELECT "+changeCols+` FROM fed_changes
		ORDER BY received_at DESC, origin DESC, kind DESC, counter DESC LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, err
	}
	return collect(rows, scanChange)
}
