package store

import (
	"context"
	"time"
)

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

// ── observed library state ───────────────────────────────────────────────────

// FedObserved is the last seen or written local projection of a replicated
// item. LocalID 0 means the item is not in the local library.
type FedObserved struct {
	ItemKey, LocalKind string
	LocalID            int64
	Projection         string // JSON
	Dots               string // JSON array of add dots applied locally; "" stores []
	Pending            string // JSON object of fields the library cannot take yet; "" stores {}
	Suppressed         bool
	ApplyError         string
}

const observedCols = "item_key, local_kind, local_id, projection, dots, pending, suppressed, apply_error"

func scanObserved(r scanner) (o FedObserved, err error) {
	err = r.Scan(&o.ItemKey, &o.LocalKind, &o.LocalID, &o.Projection, &o.Dots, &o.Pending, &o.Suppressed, &o.ApplyError)
	return
}

// PutObserved inserts or replaces an item's observed row.
func (f Federation) PutObserved(ctx context.Context, o FedObserved) error {
	return f.write(ctx, func(tx sqlRunner) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO fed_observed (`+observedCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (item_key) DO UPDATE SET local_kind = excluded.local_kind, local_id = excluded.local_id,
			projection = excluded.projection, dots = excluded.dots, pending = excluded.pending,
			suppressed = excluded.suppressed, apply_error = excluded.apply_error`,
			o.ItemKey, o.LocalKind, o.LocalID, o.Projection, orDefault(o.Dots, "[]"), orDefault(o.Pending, "{}"),
			o.Suppressed, o.ApplyError)
		return err
	})
}

// Observed returns the row of one item.
func (f Federation) Observed(ctx context.Context, key string) (FedObserved, bool, error) {
	o, err := scanObserved(f.s.R().QueryRowContext(ctx, "SELECT "+observedCols+" FROM fed_observed WHERE item_key = ?", key))
	ok, err := found(err)
	return o, ok, err
}

// ObservedByLocal finds the row of a library item; id 0 never matches.
func (f Federation) ObservedByLocal(ctx context.Context, kind string, id int64) (FedObserved, bool, error) {
	o, err := scanObserved(f.s.R().QueryRowContext(ctx,
		"SELECT "+observedCols+" FROM fed_observed WHERE local_kind = ? AND local_id = ? AND local_id <> 0", kind, id))
	ok, err := found(err)
	return o, ok, err
}

// ObservedAll lists every row ordered by key.
func (f Federation) ObservedAll(ctx context.Context) ([]FedObserved, error) {
	rows, err := f.s.R().QueryContext(ctx, "SELECT "+observedCols+" FROM fed_observed ORDER BY item_key")
	if err != nil {
		return nil, err
	}
	return collect(rows, scanObserved)
}

// DeleteObserved drops an item's row.
func (f Federation) DeleteObserved(ctx context.Context, key string) error {
	return f.exec(ctx, "DELETE FROM fed_observed WHERE item_key = ?", key)
}

// exec runs one write statement.
func (f Federation) exec(ctx context.Context, q string, args ...any) error {
	return f.write(ctx, func(tx sqlRunner) error {
		_, err := tx.ExecContext(ctx, q, args...)
		return err
	})
}

// ── search queue ─────────────────────────────────────────────────────────────

// FedSearch is a paced first search of a replicated item.
type FedSearch struct {
	ItemKey string
	Due     time.Time
	Reason  string // hint-wait | bootstrap | hint-retry
}

// QueueSearch inserts or reschedules an item's entry.
func (f Federation) QueueSearch(ctx context.Context, q FedSearch) error {
	return f.exec(ctx, `INSERT INTO fed_search_queue (item_key, due_at, reason) VALUES (?, ?, ?)
		ON CONFLICT (item_key) DO UPDATE SET due_at = excluded.due_at, reason = excluded.reason`,
		q.ItemKey, ms(q.Due), q.Reason)
}

// DueSearches returns entries due at or before now, earliest first.
func (f Federation) DueSearches(ctx context.Context, now time.Time, limit int) ([]FedSearch, error) {
	rows, err := f.s.R().QueryContext(ctx, `SELECT item_key, due_at, reason FROM fed_search_queue
		WHERE due_at <= ? ORDER BY due_at, item_key LIMIT ?`, ms(now), limit)
	if err != nil {
		return nil, err
	}
	return collect(rows, func(r scanner) (q FedSearch, err error) {
		var at int64
		err = r.Scan(&q.ItemKey, &at, &q.Reason)
		q.Due = fromMS(at)
		return
	})
}

// NextSearch returns the entry due first, if any.
func (f Federation) NextSearch(ctx context.Context) (FedSearch, bool, error) {
	var q FedSearch
	var at int64
	err := f.s.R().QueryRowContext(ctx, "SELECT item_key, due_at, reason FROM fed_search_queue ORDER BY due_at, item_key LIMIT 1").
		Scan(&q.ItemKey, &at, &q.Reason)
	q.Due = fromMS(at)
	ok, err := found(err)
	return q, ok, err
}

// SearchQueued reports whether an item has an entry.
func (f Federation) SearchQueued(ctx context.Context, key string) (bool, error) {
	var n int
	err := f.s.R().QueryRowContext(ctx, "SELECT count(*) FROM fed_search_queue WHERE item_key = ?", key).Scan(&n)
	return n > 0, err
}

// DequeueSearch removes an item's entry.
func (f Federation) DequeueSearch(ctx context.Context, key string) error {
	return f.exec(ctx, "DELETE FROM fed_search_queue WHERE item_key = ?", key)
}

// ── file checksums (writer: the checksum cache) ──────────────────────────────

// FedFileSum is the cached SHA-256 of a library file at a size and mtime.
type FedFileSum struct {
	FileID, Size, MTimeNS int64
	SHA256                string
	ComputedAt            time.Time
}

// PutFileSum inserts or replaces a file's checksum.
func (f Federation) PutFileSum(ctx context.Context, s FedFileSum) error {
	return f.exec(ctx, `INSERT INTO fed_file_sums (file_id, size, mtime_ns, sha256, computed_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (file_id) DO UPDATE SET size = excluded.size, mtime_ns = excluded.mtime_ns,
		sha256 = excluded.sha256, computed_at = excluded.computed_at`,
		s.FileID, s.Size, s.MTimeNS, s.SHA256, ms(s.ComputedAt))
}

// FileSum returns a file's cached checksum.
func (f Federation) FileSum(ctx context.Context, fileID int64) (FedFileSum, bool, error) {
	var s FedFileSum
	var at int64
	err := f.s.R().QueryRowContext(ctx, "SELECT file_id, size, mtime_ns, sha256, computed_at FROM fed_file_sums WHERE file_id = ?",
		fileID).Scan(&s.FileID, &s.Size, &s.MTimeNS, &s.SHA256, &at)
	s.ComputedAt = fromMS(at)
	ok, err := found(err)
	return s, ok, err
}

// DeleteFileSum drops a file's checksum.
func (f Federation) DeleteFileSum(ctx context.Context, fileID int64) error {
	return f.exec(ctx, "DELETE FROM fed_file_sums WHERE file_id = ?", fileID)
}

// ── peer transfers (writer: the peer downloader) ─────────────────────────────

// FedTransfer is one peer download job.
type FedTransfer struct {
	ID                                      int64
	ClientID, ItemKey, Unit, Peer, Category string
	Folder, Manifest, State                 string
	Size, Done                              int64
	Attempts                                int
	Replaces                                int64
	Error                                   string
	CreatedAt, UpdatedAt                    time.Time
}

// FedProgress is what a running transfer reports back.
type FedProgress struct {
	State    string
	Done     int64
	Attempts int
	Error    string
	At       time.Time
}

const transferCols = "id, client_id, item_key, unit, peer, category, folder, manifest, state, size, done, attempts, replaces, error, created_at, updated_at"

func scanTransfer(r scanner) (t FedTransfer, err error) {
	var created, updated int64
	err = r.Scan(&t.ID, &t.ClientID, &t.ItemKey, &t.Unit, &t.Peer, &t.Category, &t.Folder, &t.Manifest, &t.State,
		&t.Size, &t.Done, &t.Attempts, &t.Replaces, &t.Error, &created, &updated)
	t.CreatedAt, t.UpdatedAt = fromMS(created), fromMS(updated)
	return
}

// PutTransfer creates a job, or refreshes the description of the job with
// the same client id; its state and progress stay as the downloader left them.
func (f Federation) PutTransfer(ctx context.Context, t FedTransfer) error {
	return f.exec(ctx, `INSERT INTO fed_transfers (client_id, item_key, unit, peer, category, folder, manifest, state, size, replaces, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (client_id) DO UPDATE SET item_key = excluded.item_key, unit = excluded.unit, peer = excluded.peer,
		category = excluded.category, folder = excluded.folder, manifest = excluded.manifest, size = excluded.size,
		replaces = excluded.replaces, updated_at = excluded.updated_at`,
		t.ClientID, t.ItemKey, t.Unit, t.Peer, t.Category, t.Folder, orDefault(t.Manifest, "{}"), t.State, t.Size,
		t.Replaces, ms(t.CreatedAt), ms(t.UpdatedAt))
}

// TransferByClient returns the job reported to the queue under clientID.
func (f Federation) TransferByClient(ctx context.Context, clientID string) (FedTransfer, bool, error) {
	t, err := scanTransfer(f.s.R().QueryRowContext(ctx, "SELECT "+transferCols+" FROM fed_transfers WHERE client_id = ?", clientID))
	ok, err := found(err)
	return t, ok, err
}

// TransfersIn lists jobs in any of the given states, oldest first.
func (f Federation) TransfersIn(ctx context.Context, states ...string) ([]FedTransfer, error) {
	args := make([]any, len(states))
	for i, s := range states {
		args[i] = s
	}
	rows, err := f.s.R().QueryContext(ctx, "SELECT "+transferCols+` FROM fed_transfers
		WHERE state IN (`+placeholders(len(states))+`) ORDER BY id`, args...)
	if err != nil {
		return nil, err
	}
	return collect(rows, scanTransfer)
}

// SetTransferProgress records a job's state and counters.
func (f Federation) SetTransferProgress(ctx context.Context, clientID string, p FedProgress) error {
	return f.exec(ctx, "UPDATE fed_transfers SET state = ?, done = ?, attempts = ?, error = ?, updated_at = ? WHERE client_id = ?",
		p.State, p.Done, p.Attempts, p.Error, ms(p.At), clientID)
}

// DeleteTransfer drops a job.
func (f Federation) DeleteTransfer(ctx context.Context, clientID string) error {
	return f.exec(ctx, "DELETE FROM fed_transfers WHERE client_id = ?", clientID)
}

// ── offers ───────────────────────────────────────────────────────────────────

// FedOffer is a manual "get from peer" suggestion.
type FedOffer struct {
	ItemKey, Unit, Peer string
	Reason              string // stalled | not-found
	Quality             string
	CreatedAt           time.Time
}

const offerCols = "item_key, unit, peer, reason, quality, created_at"

func scanOffer(r scanner) (o FedOffer, err error) {
	var at int64
	err = r.Scan(&o.ItemKey, &o.Unit, &o.Peer, &o.Reason, &o.Quality, &at)
	o.CreatedAt = fromMS(at)
	return
}

// PutOffer inserts or replaces an offer.
func (f Federation) PutOffer(ctx context.Context, o FedOffer) error {
	return f.exec(ctx, `INSERT INTO fed_offers (`+offerCols+`) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (item_key, unit, peer) DO UPDATE SET reason = excluded.reason, quality = excluded.quality,
		created_at = excluded.created_at`, o.ItemKey, o.Unit, o.Peer, o.Reason, o.Quality, ms(o.CreatedAt))
}

// Offers lists one item's offers.
func (f Federation) Offers(ctx context.Context, key string) ([]FedOffer, error) {
	rows, err := f.s.R().QueryContext(ctx, "SELECT "+offerCols+" FROM fed_offers WHERE item_key = ? ORDER BY unit, peer", key)
	if err != nil {
		return nil, err
	}
	return collect(rows, scanOffer)
}

// AllOffers lists every offer.
func (f Federation) AllOffers(ctx context.Context) ([]FedOffer, error) {
	rows, err := f.s.R().QueryContext(ctx, "SELECT "+offerCols+" FROM fed_offers ORDER BY item_key, unit, peer")
	if err != nil {
		return nil, err
	}
	return collect(rows, scanOffer)
}

// DeleteOffer removes one offer.
func (f Federation) DeleteOffer(ctx context.Context, key, unit, peer string) error {
	return f.exec(ctx, "DELETE FROM fed_offers WHERE item_key = ? AND unit = ? AND peer = ?", key, unit, peer)
}
