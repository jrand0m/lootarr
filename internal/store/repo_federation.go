// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

// Federation keeps the replicated documents, the delta log, version vectors
// and compaction floors, and the peer runtime state. Documents and deltas
// are opaque JSON text here; the federation package owns their meaning.
// Writers: the federation worker only.
type Federation struct{ s *Store }

// Federation returns the replication repository.
func (s *Store) Federation() Federation { return Federation{s} }

// sqlRunner is what *sql.DB and *sql.Tx share, so one statement helper
// serves both plain reads and transactional writes.
type sqlRunner interface {
	ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row
}

// write runs fn in one writer transaction.
func (f Federation) write(ctx context.Context, fn func(tx sqlRunner) error) error {
	return f.s.Write(ctx, func(tx *sql.Tx) error { return fn(tx) })
}

// FedStream names one counter sequence: an origin node and a kind.
type FedStream struct{ Origin, Kind string }

// FedVector maps streams to the highest counter seen.
type FedVector map[FedStream]uint64

// ── node ─────────────────────────────────────────────────────────────────────

// FedNode is this node's single identity row.
type FedNode struct {
	NodeID, Incarnation, Mode, HLC, JoinStamp string
	EnabledAt                                 time.Time
}

// Node returns the identity row, if the node was ever enabled.
func (f Federation) Node(ctx context.Context) (FedNode, bool, error) {
	return queryOne(ctx, f.s.R(), func(r scanner) (n FedNode, err error) {
		err = scanAt(r, &n.EnabledAt, &n.NodeID, &n.Incarnation, &n.Mode, &n.HLC, &n.JoinStamp)
		return
	}, "SELECT node_id, incarnation, mode, hlc, join_stamp, enabled_at FROM fed_node WHERE id = 1")
}

// scanAt scans a row into dest and its last column, a millisecond time,
// into at.
func scanAt(r scanner, at *time.Time, dest ...any) error {
	var ms int64
	err := r.Scan(append(dest, &ms)...)
	*at = fromMS(ms)
	return err
}

// SaveNode creates the identity row. Afterwards only the mode and the last
// issued HLC change; the node id, incarnation, join stamp and enable time
// stay.
func (f Federation) SaveNode(ctx context.Context, n FedNode) error {
	return f.write(ctx, func(tx sqlRunner) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO fed_node (id, node_id, incarnation, mode, hlc, join_stamp, enabled_at) VALUES (1, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (id) DO UPDATE SET mode = excluded.mode, hlc = excluded.hlc`,
			n.NodeID, n.Incarnation, n.Mode, n.HLC, n.JoinStamp, ms(n.EnabledAt))
		return err
	})
}

// ── items ────────────────────────────────────────────────────────────────────

// FedItem is one replicated document.
type FedItem struct {
	Key, Kind string
	Present   bool
	Intent    string
	Doc       string
}

const itemCols = "item_key, kind, present, intent, doc"

func scanItem(r scanner) (FedItem, error) {
	var it FedItem
	err := r.Scan(&it.Key, &it.Kind, &it.Present, &it.Intent, &it.Doc)
	return it, err
}

func putItem(ctx context.Context, q sqlRunner, it FedItem) error {
	_, err := q.ExecContext(ctx, `INSERT INTO fed_items (`+itemCols+`) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (item_key) DO UPDATE SET kind = excluded.kind, present = excluded.present,
		intent = excluded.intent, doc = excluded.doc`, it.Key, it.Kind, it.Present, it.Intent, it.Doc)
	return err
}

func getItem(ctx context.Context, q sqlRunner, key string) (FedItem, bool, error) {
	return queryOne(ctx, q, scanItem, "SELECT "+itemCols+" FROM fed_items WHERE item_key = ?", key)
}

// PutItem inserts or replaces a document.
func (f Federation) PutItem(ctx context.Context, it FedItem) error {
	return f.write(ctx, func(tx sqlRunner) error { return putItem(ctx, tx, it) })
}

// Item returns one document.
func (f Federation) Item(ctx context.Context, key string) (FedItem, bool, error) {
	return getItem(ctx, f.s.R(), key)
}

// Items lists documents ordered by key, after the given key, optionally of
// one kind (empty kind: all).
func (f Federation) Items(ctx context.Context, kind, after string, limit int) ([]FedItem, error) {
	return queryAll(ctx, f.s.R(), scanItem, "SELECT "+itemCols+` FROM fed_items
		WHERE (? = '' OR kind = ?) AND item_key > ? ORDER BY item_key LIMIT ?`, kind, kind, after, limit)
}

// queryAll runs a read query and scans every row of its answer.
func queryAll[T any](ctx context.Context, q sqlRunner, scan func(scanner) (T, error), query string, args ...any) ([]T, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return collect(rows, scan)
}

// queryOne runs a read query and scans its one row; ok is false when it
// answers none.
func queryOne[T any](ctx context.Context, q sqlRunner, scan func(scanner) (T, error), query string, args ...any) (v T, ok bool, err error) {
	v, err = scan(q.QueryRowContext(ctx, query, args...))
	ok, err = found(err)
	return v, ok, err
}

// collect scans every row with scan and closes rows.
func collect[T any](rows *sql.Rows, scan func(scanner) (T, error)) ([]T, error) {
	defer rows.Close()
	var out []T
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// ── change log ───────────────────────────────────────────────────────────────

// FedChange is one logged delta (own or relayed).
type FedChange struct {
	Origin, Kind string
	Counter      uint64
	Stamp        string
	ItemKey      string
	Delta        string
	ReceivedAt   time.Time
	Applied      string
}

const changeCols = "origin, kind, counter, stamp, item_key, delta, received_at, applied"

func scanChange(r scanner) (FedChange, error) {
	var c FedChange
	var at int64
	err := r.Scan(&c.Origin, &c.Kind, &c.Counter, &c.Stamp, &c.ItemKey, &c.Delta, &at, &c.Applied)
	c.ReceivedAt = fromMS(at)
	return c, err
}

// appendChange stores c once per (origin, kind, counter); it reports
// whether the row is new.
func appendChange(ctx context.Context, q sqlRunner, c FedChange) (bool, error) {
	res, err := q.ExecContext(ctx, `INSERT OR IGNORE INTO fed_changes (`+changeCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		c.Origin, c.Kind, int64(c.Counter), c.Stamp, c.ItemKey, c.Delta, ms(c.ReceivedAt), c.Applied)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// AppendChange logs a delta; a repeat of the same (origin, kind, counter) is
// ignored and reports false.
func (f Federation) AppendChange(ctx context.Context, c FedChange) (added bool, err error) {
	err = f.write(ctx, func(tx sqlRunner) (err error) { added, err = appendChange(ctx, tx, c); return })
	return added, err
}

// ChangesAfter returns logged deltas above the vector (a missing stream
// counts as 0), restricted to kinds (empty: all), ordered by stream and
// counter, at most limit.
func (f Federation) ChangesAfter(ctx context.Context, v FedVector, kinds []domain.MediaKind, limit int) ([]FedChange, error) {
	streams, err := f.logStreams(ctx, kinds)
	if err != nil {
		return nil, err
	}
	var out []FedChange
	for _, st := range streams {
		if len(out) >= limit {
			break
		}
		page, err := queryAll(ctx, f.s.R(), scanChange, "SELECT "+changeCols+` FROM fed_changes
			WHERE origin = ? AND kind = ? AND counter > ? ORDER BY counter LIMIT ?`,
			st.Origin, st.Kind, int64(v[st]), limit-len(out))
		if err != nil {
			return nil, err
		}
		out = append(out, page...)
	}
	return out, nil
}

// logStreams lists the streams present in the log, ordered.
func (f Federation) logStreams(ctx context.Context, kinds []domain.MediaKind) ([]FedStream, error) {
	q := "SELECT DISTINCT origin, kind FROM fed_changes"
	args := make([]any, len(kinds))
	for i, k := range kinds {
		args[i] = string(k)
	}
	if len(kinds) > 0 {
		q += " WHERE kind IN (" + placeholders(len(kinds)) + ")"
	}
	return queryAll(ctx, f.s.R(), func(r scanner) (st FedStream, err error) {
		err = r.Scan(&st.Origin, &st.Kind)
		return
	}, q+" ORDER BY origin, kind", args...)
}

// ── vectors and floors ───────────────────────────────────────────────────────

// Vector returns a peer's vector; peer "" is this node's own seen vector.
func (f Federation) Vector(ctx context.Context, peer string) (FedVector, error) {
	return readVector(ctx, f.s.R(), "SELECT origin, kind, counter FROM fed_vectors WHERE peer = ?", peer)
}

// Floor returns the compaction floors: deltas at or below were pruned.
func (f Federation) Floor(ctx context.Context) (FedVector, error) {
	return readVector(ctx, f.s.R(), "SELECT origin, kind, counter FROM fed_floor")
}

func readVector(ctx context.Context, q sqlRunner, query string, args ...any) (FedVector, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	v := FedVector{}
	for rows.Next() {
		var st FedStream
		var n int64
		if err := rows.Scan(&st.Origin, &st.Kind, &n); err != nil {
			return nil, err
		}
		v[st] = uint64(n)
	}
	return v, rows.Err()
}

func setVector(ctx context.Context, q sqlRunner, peer string, v FedVector) error {
	for st, n := range v {
		if _, err := q.ExecContext(ctx, `INSERT INTO fed_vectors (peer, origin, kind, counter) VALUES (?, ?, ?, ?)
			ON CONFLICT (peer, origin, kind) DO UPDATE SET counter = excluded.counter`,
			peer, st.Origin, st.Kind, int64(n)); err != nil {
			return err
		}
	}
	return nil
}

// SetVector stores the given entries of a peer's vector (others stay).
func (f Federation) SetVector(ctx context.Context, peer string, v FedVector) error {
	return f.write(ctx, func(tx sqlRunner) error { return setVector(ctx, tx, peer, v) })
}

// SetFloor raises a stream's floor; a lower value is ignored.
func (f Federation) SetFloor(ctx context.Context, st FedStream, counter uint64) error {
	return f.write(ctx, func(tx sqlRunner) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO fed_floor (origin, kind, counter) VALUES (?, ?, ?)
			ON CONFLICT (origin, kind) DO UPDATE SET counter = max(counter, excluded.counter)`,
			st.Origin, st.Kind, int64(counter))
		return err
	})
}

// Prune deletes logged deltas at or below their stream's floor and returns
// how many went.
func (f Federation) Prune(ctx context.Context) (n int64, err error) {
	err = f.write(ctx, func(tx sqlRunner) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM fed_changes WHERE counter <=
			(SELECT counter FROM fed_floor f WHERE f.origin = fed_changes.origin AND f.kind = fed_changes.kind)`)
		if err == nil {
			n, err = res.RowsAffected()
		}
		return err
	})
	return n, err
}

// ── atomic merge ─────────────────────────────────────────────────────────────

// FedTx is the transaction handed to MergeTx: the log, the documents and the
// vectors it touches commit together or not at all.
type FedTx struct{ q sqlRunner }

// MergeTx runs fn in one writer transaction; an error rolls everything back.
func (f Federation) MergeTx(ctx context.Context, fn func(FedTx) error) error {
	return f.write(ctx, func(tx sqlRunner) error { return fn(FedTx{tx}) })
}

// AppendChange logs a delta once; false when it was already there.
func (t FedTx) AppendChange(ctx context.Context, c FedChange) (bool, error) {
	return appendChange(ctx, t.q, c)
}

// HasChange reports whether the log holds the delta (origin, kind, counter).
func (t FedTx) HasChange(ctx context.Context, origin, kind string, counter uint64) (bool, error) {
	var n int
	err := t.q.QueryRowContext(ctx, "SELECT count(*) FROM fed_changes WHERE origin = ? AND kind = ? AND counter = ?",
		origin, kind, int64(counter)).Scan(&n)
	return n > 0, err
}

// PutItem inserts or replaces a document.
func (t FedTx) PutItem(ctx context.Context, it FedItem) error { return putItem(ctx, t.q, it) }

// Item reads a document, seeing this transaction's writes.
func (t FedTx) Item(ctx context.Context, key string) (FedItem, bool, error) {
	return getItem(ctx, t.q, key)
}

// SetVector stores entries of a peer's vector ("" = own).
func (t FedTx) SetVector(ctx context.Context, peer string, v FedVector) error {
	return setVector(ctx, t.q, peer, v)
}

// ── peers ────────────────────────────────────────────────────────────────────

// FedPeer is the runtime state of a configured peer.
type FedPeer struct {
	NodeID, FirstHello string
	LastSyncAt         *time.Time
	LastError          string
	Mode, Protocol     string
	Kinds              string // JSON array
	Paused             string
	Forgotten          bool
}

// PutPeer inserts or replaces a peer's state.
func (f Federation) PutPeer(ctx context.Context, p FedPeer) error {
	return f.write(ctx, func(tx sqlRunner) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO fed_peers (node_id, first_hello, last_sync_at, last_error, mode, protocol, kinds, paused, forgotten)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (node_id) DO UPDATE SET first_hello = excluded.first_hello, last_sync_at = excluded.last_sync_at,
			last_error = excluded.last_error, mode = excluded.mode, protocol = excluded.protocol, kinds = excluded.kinds,
			paused = excluded.paused, forgotten = excluded.forgotten`,
			p.NodeID, p.FirstHello, nullMS(p.LastSyncAt), p.LastError, p.Mode, p.Protocol, p.Kinds, p.Paused, p.Forgotten)
		return err
	})
}

// Peers lists every peer's state ordered by node id.
func (f Federation) Peers(ctx context.Context) ([]FedPeer, error) {
	return queryAll(ctx, f.s.R(), func(r scanner) (p FedPeer, err error) {
		var at sql.NullInt64
		err = r.Scan(&p.NodeID, &p.FirstHello, &at, &p.LastError, &p.Mode, &p.Protocol, &p.Kinds, &p.Paused, &p.Forgotten)
		p.LastSyncAt = ptrMS(at)
		return
	}, `SELECT node_id, first_hello, last_sync_at, last_error, mode, protocol, kinds, paused, forgotten
		FROM fed_peers ORDER BY node_id`)
}
