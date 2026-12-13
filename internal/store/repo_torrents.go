// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/lifecycle"
)

// Torrents is the torrent archive (writer: the torrent keeper): one record
// per torrent a download client has listed, its .torrent bytes and the
// re-download offers made from it. Records outlive the torrent and its
// download and go only by Forget.
type Torrents struct{ s *Store }

// Torrents returns the torrent archive repository.
func (s *Store) Torrents() Torrents { return Torrents{s} }

// MetadataState says whether a record's .torrent bytes are stored.
type MetadataState string

// Metadata states.
const (
	MetaNone        MetadataState = "none"
	MetaStored      MetadataState = "stored"
	MetaTooLarge    MetadataState = "too-large"
	MetaUnsupported MetadataState = "unsupported"
)

// TorrentSeen is one torrent as its client lists it now.
type TorrentSeen struct {
	InfoHash, Name, Category, Magnet, SavePath string
	Size                                       int64
	Private                                    bool
	Trackers                                   []string // origins
	Phase                                      lifecycle.Phase
	CompletedOn                                *time.Time
	Ratio                                      float64       // uploaded / downloaded, as the client reports it
	SeedingTime                                time.Duration // how long it has seeded, as the client reports it
}

// TorrentRemoval is how and why a torrent left its client.
type TorrentRemoval struct {
	At           time.Time `json:"at"`
	Reason       string    `json:"reason"`
	Cause        string    `json:"cause"`
	By           string    `json:"by"`
	FilesRemoved int       `json:"filesRemoved"`
	FilesKept    int       `json:"filesKept"`
}

// TorrentRecord is one archived torrent.
type TorrentRecord struct {
	ID                  int64
	Client, InfoHash    string
	Name                string
	Size                int64
	Category            string
	Magnet              string // plain
	Private             bool
	Trackers            []string
	Files               []lifecycle.File
	SavePath            string
	Phase               lifecycle.Phase
	CompletedOn         *time.Time
	Ratio               float64
	SeedingTime         time.Duration
	DownloadID          int64 // 0 = not grabbed
	FirstSeen, LastSeen time.Time
	InClient            bool
	Metadata            MetadataState
	Verdict             lifecycle.Verdict
	VerdictFiles        []lifecycle.FileVerdict
	VerdictAt           *time.Time
	Plan                []byte // JSON removal plan; nil when none
	Removal             *TorrentRemoval
}

// TorrentFilter narrows Page; zero fields match everything.
type TorrentFilter struct {
	Client   string
	Grabbed  *bool
	InClient *bool
	Query    string // name substring, case-insensitive
}

// TorrentOffer is an offer to download a torrent again for an item whose
// library file went missing.
type TorrentOffer struct {
	ID, TorrentID int64
	Item          domain.ItemRef
	Path, State   string
	OfferedAt     time.Time
	ClosedAt      *time.Time
}

// ErrBadCursor rejects a cursor that is not one Page returned.
var ErrBadCursor = errors.New("malformed cursor")

// seal seals a value of a private torrent.
func (r Torrents) seal(private bool, plain string) (string, error) {
	if !private {
		return plain, nil
	}
	return r.s.Encrypt(plain)
}

// unseal opens a value seal produced.
func (r Torrents) unseal(private bool, v string) (string, error) {
	if !private {
		return v, nil
	}
	return r.s.Decrypt(v)
}

// jsonArray encodes a list, an absent one as [].
func jsonArray[T any](v []T) string {
	if v == nil {
		v = []T{}
	}
	return jsonText(v)
}

// reappeared clears the grab link and the removal of a record that left its
// client, unless a download of that client and hash is still live. A record
// the client kept listing keeps both: its download was removed while the
// torrent stayed (the cleanup offers it as given up).
const reappeared = `UPDATE torrents SET download_id = NULL, removed_at = NULL, removed_reason = '', removed_cause = '',
	removed_by = '', files_removed = 0, files_kept = 0
	WHERE client = ? AND info_hash = ? AND in_client = 0
	AND NOT EXISTS (SELECT 1 FROM downloads d WHERE d.downloader = torrents.client
		AND lower(d.download_id) = torrents.info_hash AND d.state <> 'removed')`

const upsertTorrent = `INSERT INTO torrents (client, info_hash, name, size, category, magnet, private, trackers, save_path,
	phase, completed_on, ratio, seeding_seconds, first_seen, last_seen) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	ON CONFLICT (client, info_hash) DO UPDATE SET name = excluded.name, size = excluded.size,
	category = excluded.category, magnet = excluded.magnet, private = excluded.private, trackers = excluded.trackers,
	save_path = excluded.save_path, phase = excluded.phase, completed_on = excluded.completed_on,
	ratio = excluded.ratio, seeding_seconds = excluded.seeding_seconds, last_seen = excluded.last_seen, in_client = 1
	RETURNING id`

// Upsert records the torrents a client lists now, in one transaction, and
// returns their ids by lower-case hash. A record keeps its first sighting;
// one that had left the client loses its grab link and removal unless a
// download of the hash is still live.
func (r Torrents) Upsert(ctx context.Context, client string, seen []TorrentSeen, now time.Time) (map[string]int64, error) {
	ids := map[string]int64{}
	err := r.s.Write(ctx, func(tx *sql.Tx) error {
		for _, t := range seen {
			id, err := r.upsertOne(ctx, tx, client, t, now)
			if err != nil {
				return err
			}
			ids[strings.ToLower(t.InfoHash)] = id
		}
		return nil
	})
	return ids, err
}

func (r Torrents) upsertOne(ctx context.Context, tx *sql.Tx, client string, t TorrentSeen, now time.Time) (int64, error) {
	hash := strings.ToLower(t.InfoHash)
	magnet, err := r.seal(t.Private, t.Magnet)
	if err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, reappeared, client, hash); err != nil {
		return 0, err
	}
	var id int64
	err = tx.QueryRowContext(ctx, upsertTorrent, client, hash, t.Name, t.Size, t.Category, magnet, t.Private,
		jsonArray(t.Trackers), t.SavePath, string(t.Phase), nullMS(t.CompletedOn), t.Ratio, int64(t.SeedingTime/time.Second), ms(now), ms(now)).Scan(&id)
	return id, err
}

// MarkGone marks the records of a client that it no longer lists and that
// were last seen before the cutoff as out of the client; it returns how
// many.
func (r Torrents) MarkGone(ctx context.Context, client string, listed []string, before time.Time) (int, error) {
	hashes := make([]string, len(listed))
	for i, h := range listed {
		hashes[i] = strings.ToLower(h)
	}
	var n int64
	err := r.s.Write(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE torrents SET in_client = 0 WHERE client = ? AND in_client = 1
			AND last_seen < ? AND info_hash NOT IN (SELECT value FROM json_each(?))`, client, ms(before), jsonArray(hashes))
		if err == nil {
			n, err = res.RowsAffected()
		}
		return err
	})
	return int(n), err
}

// Link records the lootarr download that grabbed the torrent.
func (r Torrents) Link(ctx context.Context, id, downloadID int64) error {
	return r.s.exec(ctx, "UPDATE torrents SET download_id = ? WHERE id = ?", downloadID, id)
}

const torrentCols = `id, client, info_hash, name, size, category, magnet, private, trackers, files, save_path, phase,
	completed_on, download_id, first_seen, last_seen, in_client, metadata, verdict, verdict_files, verdict_at, plan,
	removed_at, removed_reason, removed_cause, removed_by, files_removed, files_kept, ratio, seeding_seconds`

// torrentRow is a record as stored, before decoding.
type torrentRow struct {
	x                              TorrentRecord
	trackers, files, verdictFiles  string
	phase, metadata, verdict       string
	completed, download, verdictAt sql.NullInt64
	first, last                    int64
	removedAt                      sql.NullInt64
	removal                        TorrentRemoval
	seeding                        int64
}

func (r Torrents) scan(sc scanner) (TorrentRecord, error) {
	var w torrentRow
	x := &w.x
	rm := &w.removal
	if err := sc.Scan(&x.ID, &x.Client, &x.InfoHash, &x.Name, &x.Size, &x.Category, &x.Magnet, &x.Private, &w.trackers,
		&w.files, &x.SavePath, &w.phase, &w.completed, &w.download, &w.first, &w.last, &x.InClient, &w.metadata,
		&w.verdict, &w.verdictFiles, &w.verdictAt, &x.Plan, &w.removedAt, &rm.Reason, &rm.Cause, &rm.By,
		&rm.FilesRemoved, &rm.FilesKept, &x.Ratio, &w.seeding); err != nil {
		return TorrentRecord{}, err
	}
	return r.decode(w)
}

// decode turns a stored row into a record, opening a private magnet.
func (r Torrents) decode(w torrentRow) (TorrentRecord, error) {
	x := w.x
	x.Phase, x.Metadata, x.Verdict = lifecycle.Phase(w.phase), MetadataState(w.metadata), lifecycle.Verdict(w.verdict)
	x.CompletedOn, x.VerdictAt, x.DownloadID = ptrMS(w.completed), ptrMS(w.verdictAt), w.download.Int64
	x.FirstSeen, x.LastSeen, x.SeedingTime = fromMS(w.first), fromMS(w.last), time.Duration(w.seeding)*time.Second
	if at := ptrMS(w.removedAt); at != nil {
		w.removal.At = *at
		x.Removal = &w.removal
	}
	var err error
	x.Magnet, err = r.unseal(x.Private, x.Magnet)
	err = errors.Join(err, json.Unmarshal([]byte(w.trackers), &x.Trackers), json.Unmarshal([]byte(w.files), &x.Files),
		json.Unmarshal([]byte(w.verdictFiles), &x.VerdictFiles))
	return x, err
}

func (r Torrents) list(ctx context.Context, where string, args ...any) ([]TorrentRecord, error) {
	return queryAll(ctx, r.s.R(), r.scan, "SELECT "+torrentCols+" FROM torrents WHERE "+where, args...)
}

func (r Torrents) one(ctx context.Context, where string, args ...any) (TorrentRecord, bool, error) {
	return queryOne(ctx, r.s.R(), r.scan, "SELECT "+torrentCols+" FROM torrents WHERE "+where, args...)
}

// ByClient lists the records a client lists now, by id.
func (r Torrents) ByClient(ctx context.Context, client string) ([]TorrentRecord, error) {
	return r.list(ctx, "client = ? AND in_client = 1 ORDER BY id", client)
}

// Get returns one record.
func (r Torrents) Get(ctx context.Context, id int64) (TorrentRecord, bool, error) {
	return r.one(ctx, "id = ?", id)
}

// ByDownload returns the latest record linked to a lootarr download.
func (r Torrents) ByDownload(ctx context.Context, downloadID int64) (TorrentRecord, bool, error) {
	return r.one(ctx, "download_id = ? ORDER BY id DESC LIMIT 1", downloadID)
}

// ByHash lists the records of a hash on every client, by id.
func (r Torrents) ByHash(ctx context.Context, hash string) ([]TorrentRecord, error) {
	return r.list(ctx, "info_hash = ? ORDER BY id", strings.ToLower(hash))
}

// MissingMetadata lists up to limit records in a client whose .torrent
// bytes were never fetched, first seen first.
func (r Torrents) MissingMetadata(ctx context.Context, client string, limit int) ([]TorrentRecord, error) {
	return r.list(ctx, "client = ? AND in_client = 1 AND metadata = 'none' ORDER BY first_seen, id LIMIT ?", client, limit)
}

// Pending lists the records with a removal in progress, by id.
func (r Torrents) Pending(ctx context.Context) ([]TorrentRecord, error) {
	return r.list(ctx, "plan IS NOT NULL ORDER BY id")
}

// pageCursor is a parsed "<last seen ms>|<id>" cursor; the empty one is
// before every record.
type pageCursor struct{ seen, id int64 }

func parsePageCursor(c string) (pageCursor, error) {
	if c == "" {
		return pageCursor{math.MaxInt64, math.MaxInt64}, nil
	}
	a, b, _ := strings.Cut(c, "|")
	seen, err1 := strconv.ParseInt(a, 10, 64)
	id, err2 := strconv.ParseInt(b, 10, 64)
	if err1 != nil || err2 != nil {
		return pageCursor{}, fmt.Errorf("%w: %q", ErrBadCursor, c)
	}
	return pageCursor{seen, id}, nil
}

func (c pageCursor) String() string {
	return strconv.FormatInt(c.seen, 10) + "|" + strconv.FormatInt(c.id, 10)
}

// optional binds an absent filter as NULL.
func optional(b *bool) any {
	if b == nil {
		return nil
	}
	return *b
}

// Page lists records last seen first (then by id, descending), limit at a
// time from cursor, and returns the cursor of the next page ("" on the last).
func (r Torrents) Page(ctx context.Context, f TorrentFilter, cursor string, limit int) ([]TorrentRecord, string, error) {
	limit = max(limit, 1)
	cur, err := parsePageCursor(cursor)
	if err != nil {
		return nil, "", err
	}
	grabbed, inClient := optional(f.Grabbed), optional(f.InClient)
	out, err := r.list(ctx, `(? = '' OR client = ?) AND (? IS NULL OR (download_id IS NOT NULL) = ?)
		AND (? IS NULL OR in_client = ?) AND (? = '' OR instr(lower(name), lower(?)) > 0)
		AND (last_seen < ? OR (last_seen = ? AND id < ?)) ORDER BY last_seen DESC, id DESC LIMIT ?`,
		f.Client, f.Client, grabbed, grabbed, inClient, inClient, f.Query, f.Query, cur.seen, cur.seen, cur.id, limit+1)
	if err != nil || len(out) <= limit {
		return out, "", err
	}
	last := out[limit-1]
	return out[:limit], pageCursor{ms(last.LastSeen), last.ID}.String(), nil
}

// PutMetadata stores a record's .torrent bytes, sealed when private, and
// marks its metadata stored.
func (r Torrents) PutMetadata(ctx context.Context, id int64, b []byte, private bool, now time.Time) error {
	sealed, err := r.seal(private, string(b))
	if err != nil {
		return err
	}
	return r.s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO torrent_metadata (torrent_id, bytes, sealed, stored_at)
			VALUES (?, ?, ?, ?)`, id, []byte(sealed), private, ms(now)); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "UPDATE torrents SET metadata = ? WHERE id = ?", string(MetaStored), id)
		return err
	})
}

// Metadata returns a record's .torrent bytes, opened.
func (r Torrents) Metadata(ctx context.Context, id int64) ([]byte, bool, error) {
	var b []byte
	var sealed bool
	ok, err := found(r.s.R().QueryRowContext(ctx, "SELECT bytes, sealed FROM torrent_metadata WHERE torrent_id = ?", id).
		Scan(&b, &sealed))
	if !ok {
		return nil, false, err
	}
	plain, err := r.unseal(sealed, string(b))
	return []byte(plain), err == nil, err
}

// SetMetadataState records why a record has no .torrent bytes.
func (r Torrents) SetMetadataState(ctx context.Context, id int64, st MetadataState) error {
	return r.s.exec(ctx, "UPDATE torrents SET metadata = ? WHERE id = ?", string(st), id)
}

// SetFiles records a torrent's files.
func (r Torrents) SetFiles(ctx context.Context, id int64, files []lifecycle.File) error {
	return r.s.exec(ctx, "UPDATE torrents SET files = ? WHERE id = ?", jsonArray(files), id)
}

// SetVerdict caches whether the library holds a torrent's files.
func (r Torrents) SetVerdict(ctx context.Context, id int64, v lifecycle.Verdict, files []lifecycle.FileVerdict, at time.Time) error {
	return r.s.exec(ctx, "UPDATE torrents SET verdict = ?, verdict_files = ?, verdict_at = ? WHERE id = ?",
		string(v), jsonArray(files), ms(at), id)
}

// SetPlan records the removal in progress; nil clears it.
func (r Torrents) SetPlan(ctx context.Context, id int64, plan []byte) error {
	var v any
	if plan != nil {
		v = string(plan)
	}
	return r.s.exec(ctx, "UPDATE torrents SET plan = ? WHERE id = ?", v, id)
}

// MarkRemoved records that a torrent left its client: the removal is kept,
// the plan cleared.
func (r Torrents) MarkRemoved(ctx context.Context, id int64, rm TorrentRemoval) error {
	return r.setRemoval(ctx, id, rm, ", plan = NULL, in_client = 0")
}

// RecordRemoval records the removal of a torrent's download while the
// torrent may still be in its client: the record stays in the client and
// keeps its plan.
func (r Torrents) RecordRemoval(ctx context.Context, id int64, rm TorrentRemoval) error {
	return r.setRemoval(ctx, id, rm, "")
}

// setRemoval stores a torrent's removal; also adds more assignments to the
// update.
func (r Torrents) setRemoval(ctx context.Context, id int64, rm TorrentRemoval, also string) error {
	return r.s.exec(ctx, `UPDATE torrents SET removed_at = ?, removed_reason = ?, removed_cause = ?, removed_by = ?,
		files_removed = ?, files_kept = ?`+also+` WHERE id = ?`, ms(rm.At), rm.Reason, rm.Cause, rm.By, rm.FilesRemoved, rm.FilesKept, id)
}

// Forget drops a record with its .torrent bytes and offers.
func (r Torrents) Forget(ctx context.Context, id int64) error {
	return r.s.exec(ctx, "DELETE FROM torrents WHERE id = ?", id)
}

// PutOffer opens an offer; while one is open for the torrent and item it is
// returned instead, with created false.
func (r Torrents) PutOffer(ctx context.Context, o TorrentOffer) (int64, bool, error) {
	var id int64
	created := true
	err := r.s.Write(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `INSERT INTO torrent_offers (torrent_id, item_kind, item_id, file_path, offered_at)
			VALUES (?, ?, ?, ?, ?) ON CONFLICT (torrent_id, item_kind, item_id) WHERE state = 'open' DO NOTHING RETURNING id`,
			o.TorrentID, string(o.Item.Kind), o.Item.ID, o.Path, ms(o.OfferedAt)).Scan(&id)
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		created = false
		return tx.QueryRowContext(ctx, `SELECT id FROM torrent_offers WHERE torrent_id = ? AND item_kind = ? AND item_id = ?
			AND state = 'open'`, o.TorrentID, string(o.Item.Kind), o.Item.ID).Scan(&id)
	})
	return id, created && err == nil, err
}

const torrentOfferCols = "id, torrent_id, item_kind, item_id, file_path, state, offered_at, closed_at"

func scanTorrentOffer(sc scanner) (TorrentOffer, error) {
	var o TorrentOffer
	var kind string
	var at int64
	var closed sql.NullInt64
	err := sc.Scan(&o.ID, &o.TorrentID, &kind, &o.Item.ID, &o.Path, &o.State, &at, &closed)
	o.Item.Kind, o.OfferedAt, o.ClosedAt = domain.MediaKind(kind), fromMS(at), ptrMS(closed)
	return o, err
}

// Offers lists the offers in a state ("" = all), newest first.
func (r Torrents) Offers(ctx context.Context, state string) ([]TorrentOffer, error) {
	return queryAll(ctx, r.s.R(), scanTorrentOffer, "SELECT "+torrentOfferCols+` FROM torrent_offers
		WHERE (?1 = '' OR state = ?1) ORDER BY offered_at DESC, id DESC`, state)
}

// Offer returns one offer.
func (r Torrents) Offer(ctx context.Context, id int64) (TorrentOffer, bool, error) {
	return queryOne(ctx, r.s.R(), scanTorrentOffer, "SELECT "+torrentOfferCols+" FROM torrent_offers WHERE id = ?", id)
}

// OpenOffersOf lists the open offers for an item, by id.
func (r Torrents) OpenOffersOf(ctx context.Context, item domain.ItemRef) ([]TorrentOffer, error) {
	return queryAll(ctx, r.s.R(), scanTorrentOffer, "SELECT "+torrentOfferCols+` FROM torrent_offers
		WHERE item_kind = ? AND item_id = ? AND state = 'open' ORDER BY id`, string(item.Kind), item.ID)
}

// CloseOffer closes an open offer in state; a closed one stays as it is.
func (r Torrents) CloseOffer(ctx context.Context, id int64, state string, at time.Time) error {
	return r.s.exec(ctx, "UPDATE torrent_offers SET state = ?, closed_at = ? WHERE id = ? AND state = 'open'", state, ms(at), id)
}
