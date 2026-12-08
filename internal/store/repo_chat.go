// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// Chat is the repository of chat-bot state (writer: the chat service, one
// runner per instance).
type Chat struct{ s *Store }

// Chat returns the chat-bot repository.
func (s *Store) Chat() Chat { return Chat{s} }

// Update states.
const (
	UpdateStarted = "started"
	UpdateDone    = "done"
)

// Cursor is the next update id to ask for (0 when none was handled yet).
func (r Chat) Cursor(ctx context.Context, instance string) (int64, error) {
	var next int64
	err := r.s.R().QueryRowContext(ctx, "SELECT next_id FROM chat_cursors WHERE instance = ?", instance).Scan(&next)
	_, err = found(err)
	return next, err
}

// BeginUpdate records that update id is being handled and returns the state
// it already had ("" when it is new).
func (r Chat) BeginUpdate(ctx context.Context, instance string, id int64, now time.Time) (string, error) {
	var prev string
	err := r.s.Write(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, "SELECT state FROM chat_updates WHERE instance = ? AND update_id = ?", instance, id).Scan(&prev)
		if ok, err := found(err); err != nil || ok {
			return err
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO chat_updates (instance, update_id, state, at) VALUES (?, ?, ?, ?)",
			instance, id, UpdateStarted, ms(now))
		return err
	})
	return prev, err
}

// FinishUpdate marks update id done, moves the cursor past it and queues the
// replies, in one transaction.
func (r Chat) FinishUpdate(ctx context.Context, instance string, id int64, now time.Time, replies []ChatOutbox) error {
	return r.s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO chat_updates (instance, update_id, state, at) VALUES (?, ?, ?, ?)
			ON CONFLICT (instance, update_id) DO UPDATE SET state = excluded.state, at = excluded.at`,
			instance, id, UpdateDone, ms(now)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO chat_cursors (instance, next_id, updated_at) VALUES (?, ?, ?)
			ON CONFLICT (instance) DO UPDATE SET next_id = max(next_id, excluded.next_id), updated_at = excluded.updated_at`,
			instance, id+1, ms(now)); err != nil {
			return err
		}
		return enqueue(ctx, tx, replies)
	})
}

// ── outbox ───────────────────────────────────────────────────────────────────

// Outbox entry states.
const (
	OutboxPending = "pending"
	OutboxSent    = "sent"
	OutboxDropped = "dropped"
)

// ChatOutbox is one message waiting to be sent (or edited) in a chat.
type ChatOutbox struct {
	ID        int64
	Instance  string
	ChatID    int64
	EditID    int64 // message to edit; 0 sends a new one
	Coalesce  string
	Message   abi.ChatMessage
	Attempts  int
	NextAt    time.Time
	ExpiresAt time.Time
	State     string
	MessageID int64
	Error     string
	CreatedAt time.Time
}

// Enqueue queues entries; an unsent entry of the same instance and chat
// with the same non-empty coalescing key is replaced instead.
func (r Chat) Enqueue(ctx context.Context, entries ...ChatOutbox) error {
	return r.s.Write(ctx, func(tx *sql.Tx) error { return enqueue(ctx, tx, entries) })
}

func enqueue(ctx context.Context, tx *sql.Tx, entries []ChatOutbox) error {
	for _, e := range entries {
		msg, err := json.Marshal(e.Message)
		if err != nil {
			return err
		}
		if e.Coalesce != "" {
			res, err := tx.ExecContext(ctx, `UPDATE chat_outbox SET message = ?, edit_id = ?, attempts = 0, next_at = ?, expires_at = ?, error = ''
				WHERE instance = ? AND chat_id = ? AND coalesce_key = ? AND state = 'pending'`,
				string(msg), e.EditID, ms(e.NextAt), ms(e.ExpiresAt), e.Instance, e.ChatID, e.Coalesce)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n > 0 {
				continue
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO chat_outbox (instance, chat_id, edit_id, coalesce_key, message, next_at, expires_at, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, e.Instance, e.ChatID, e.EditID, e.Coalesce, string(msg), ms(e.NextAt), ms(e.ExpiresAt), ms(e.CreatedAt)); err != nil {
			return err
		}
	}
	return nil
}

const chatOutboxCols = `id, instance, chat_id, edit_id, coalesce_key, message, attempts, next_at, expires_at, state, message_id, error, created_at`

func scanOutbox(sc rowScanner) (ChatOutbox, error) {
	var e ChatOutbox
	var msg string
	var next, exp, created int64
	if err := sc.Scan(&e.ID, &e.Instance, &e.ChatID, &e.EditID, &e.Coalesce, &msg, &e.Attempts, &next, &exp, &e.State,
		&e.MessageID, &e.Error, &created); err != nil {
		return e, err
	}
	e.NextAt, e.ExpiresAt, e.CreatedAt = fromMS(next), fromMS(exp), fromMS(created)
	return e, json.Unmarshal([]byte(msg), &e.Message)
}

// Pending lists an instance's unsent entries in queue order.
func (r Chat) Pending(ctx context.Context, instance string) ([]ChatOutbox, error) {
	rows, err := r.s.R().QueryContext(ctx, "SELECT "+chatOutboxCols+" FROM chat_outbox WHERE instance = ? AND state = 'pending' ORDER BY id", instance)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ChatOutbox
	for rows.Next() {
		e, err := scanOutbox(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Outbox returns one entry.
func (r Chat) Outbox(ctx context.Context, id int64) (ChatOutbox, bool, error) {
	e, err := scanOutbox(r.s.R().QueryRowContext(ctx, "SELECT "+chatOutboxCols+" FROM chat_outbox WHERE id = ?", id))
	ok, err := found(err)
	return e, ok, err
}

// Sent marks an entry delivered as message messageID.
func (r Chat) Sent(ctx context.Context, id, messageID int64) error {
	return r.exec(ctx, "UPDATE chat_outbox SET state = 'sent', message_id = ?, error = '' WHERE id = ?", messageID, id)
}

// Retry schedules another attempt.
func (r Chat) Retry(ctx context.Context, id int64, attempts int, next time.Time, reason string) error {
	return r.exec(ctx, "UPDATE chat_outbox SET attempts = ?, next_at = ?, error = ? WHERE id = ?", attempts, ms(next), reason, id)
}

// Resend turns an edit whose message is gone into a new message.
func (r Chat) Resend(ctx context.Context, id int64) error {
	return r.exec(ctx, "UPDATE chat_outbox SET edit_id = 0 WHERE id = ?", id)
}

// Drop gives an entry up.
func (r Chat) Drop(ctx context.Context, id int64, reason string) error {
	return r.exec(ctx, "UPDATE chat_outbox SET state = 'dropped', error = ? WHERE id = ?", reason, id)
}

func (r Chat) exec(ctx context.Context, q string, args ...any) error {
	return r.s.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, q, args...)
		return err
	})
}

// ── users and pairing ────────────────────────────────────────────────────────

// Users are the users paired with an instance, by id.
func (r Chat) Users(ctx context.Context, instance string) ([]int64, error) {
	return column[int64](ctx, r.s.R(), "SELECT user_id FROM chat_users WHERE instance = ? ORDER BY user_id", instance)
}

// AddUser pairs a user (again pairing changes nothing).
func (r Chat) AddUser(ctx context.Context, instance string, user int64, now time.Time) error {
	return r.exec(ctx, "INSERT OR IGNORE INTO chat_users (instance, user_id, paired_at) VALUES (?, ?, ?)", instance, user, ms(now))
}

// RemoveUser unpairs a user.
func (r Chat) RemoveUser(ctx context.Context, instance string, user int64) error {
	return r.exec(ctx, "DELETE FROM chat_users WHERE instance = ? AND user_id = ?", instance, user)
}

// ClearUsers unpairs every user of an instance.
func (r Chat) ClearUsers(ctx context.Context, instance string) error {
	return r.exec(ctx, "DELETE FROM chat_users WHERE instance = ?", instance)
}

// ChatPairing is an instance's live pairing code.
type ChatPairing struct {
	Hash      string
	ExpiresAt time.Time
	Failures  int
}

// SetPairing replaces the instance's pairing code.
func (r Chat) SetPairing(ctx context.Context, instance, hash string, expires time.Time) error {
	return r.exec(ctx, `INSERT INTO chat_pairing (instance, code_hash, expires_at, failures) VALUES (?, ?, ?, 0)
		ON CONFLICT (instance) DO UPDATE SET code_hash = excluded.code_hash, expires_at = excluded.expires_at, failures = 0`,
		instance, hash, ms(expires))
}

// Pairing returns the instance's pairing code, if any.
func (r Chat) Pairing(ctx context.Context, instance string) (ChatPairing, bool, error) {
	var p ChatPairing
	var exp int64
	err := r.s.R().QueryRowContext(ctx, "SELECT code_hash, expires_at, failures FROM chat_pairing WHERE instance = ?", instance).
		Scan(&p.Hash, &exp, &p.Failures)
	p.ExpiresAt = fromMS(exp)
	ok, err := found(err)
	return p, ok, err
}

// PairingFailed counts a wrong code.
func (r Chat) PairingFailed(ctx context.Context, instance string) error {
	return r.exec(ctx, "UPDATE chat_pairing SET failures = failures + 1 WHERE instance = ?", instance)
}

// DeletePairing withdraws the instance's pairing code.
func (r Chat) DeletePairing(ctx context.Context, instance string) error {
	return r.exec(ctx, "DELETE FROM chat_pairing WHERE instance = ?", instance)
}

// Prune forgets handled updates and finished outbox entries older than before.
func (r Chat) Prune(ctx context.Context, before time.Time) error {
	return r.s.Write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "DELETE FROM chat_updates WHERE at < ?", ms(before)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM chat_outbox WHERE state <> 'pending' AND created_at < ?", ms(before)); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "DELETE FROM chat_tokens WHERE expires_at < ?", ms(before))
		return err
	})
}

// ── button tokens ────────────────────────────────────────────────────────────

// ChatToken is what an inline button does, behind the opaque token it
// carries. A one-shot token works once; one-shot tokens of a group are used
// up together (the buttons of one confirmation).
type ChatToken struct {
	Instance  string
	Token     string
	ChatID    int64
	UserID    int64
	Action    json.RawMessage
	Once      bool
	Group     string
	ExpiresAt time.Time
}

// TokenStatus is the outcome of pressing a button.
type TokenStatus int

// Token outcomes.
const (
	TokenOK TokenStatus = iota
	TokenUnknown
	TokenExpired
	TokenUsed
)

// PutTokens stores tokens.
func (r Chat) PutTokens(ctx context.Context, tokens ...ChatToken) error {
	return r.s.Write(ctx, func(tx *sql.Tx) error {
		for _, t := range tokens {
			if _, err := tx.ExecContext(ctx, `INSERT INTO chat_tokens (instance, token, chat_id, user_id, action, once, grp, expires_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, t.Instance, t.Token, t.ChatID, t.UserID, string(t.Action), t.Once, t.Group, ms(t.ExpiresAt)); err != nil {
				return err
			}
		}
		return nil
	})
}

// UseToken presses a button in chat by user: it returns the token and
// whether it may act. A token made for another chat or user is unknown to
// them and stays untouched. A one-shot token (and its group) is marked used
// in the same transaction, so two presses never both act.
func (r Chat) UseToken(ctx context.Context, instance, token string, chat, user int64, now time.Time) (ChatToken, TokenStatus, error) {
	var t ChatToken
	status := TokenUnknown
	err := r.s.Write(ctx, func(tx *sql.Tx) error {
		var action string
		var exp int64
		var used sql.NullInt64
		err := tx.QueryRowContext(ctx, `SELECT chat_id, user_id, action, once, grp, expires_at, used_at FROM chat_tokens
			WHERE instance = ? AND token = ?`, instance, token).Scan(&t.ChatID, &t.UserID, &action, &t.Once, &t.Group, &exp, &used)
		if ok, err := found(err); err != nil || !ok || t.ChatID != chat || t.UserID != user {
			return err
		}
		t.Instance, t.Token, t.Action, t.ExpiresAt = instance, token, json.RawMessage(action), fromMS(exp)
		switch {
		case used.Valid:
			status = TokenUsed
		case !now.Before(t.ExpiresAt):
			status = TokenExpired
		default:
			status = TokenOK
			return markUsed(ctx, tx, t, now)
		}
		return nil
	})
	return t, status, err
}

func markUsed(ctx context.Context, tx *sql.Tx, t ChatToken, now time.Time) error {
	switch {
	case !t.Once:
		return nil
	case t.Group != "":
		_, err := tx.ExecContext(ctx, "UPDATE chat_tokens SET used_at = ? WHERE instance = ? AND grp = ?", ms(now), t.Instance, t.Group)
		return err
	}
	_, err := tx.ExecContext(ctx, "UPDATE chat_tokens SET used_at = ? WHERE instance = ? AND token = ?", ms(now), t.Instance, t.Token)
	return err
}

// ChatFollow is the chat and user a priority's messages go to.
type ChatFollow struct {
	Priority  int64
	Instance  string
	ChatID    int64
	UserID    int64
	CreatedAt time.Time
}

const followSQL = `INSERT OR REPLACE INTO chat_priority_follows (priority_id, instance, chat_id, user_id, created_at)
	VALUES (?, ?, ?, ?, ?)`

// Follow makes a chat and user the follower of a priority (replacing any).
func (r Chat) Follow(ctx context.Context, f ChatFollow) error {
	return r.exec(ctx, followSQL, f.Priority, f.Instance, f.ChatID, f.UserID, ms(f.CreatedAt))
}

// Follower is a priority's follower, if any.
func (r Chat) Follower(ctx context.Context, priority int64) (ChatFollow, bool, error) {
	f := ChatFollow{Priority: priority}
	var at int64
	err := r.s.R().QueryRowContext(ctx, `SELECT instance, chat_id, user_id, created_at FROM chat_priority_follows WHERE priority_id = ?`,
		priority).Scan(&f.Instance, &f.ChatID, &f.UserID, &at)
	ok, err := found(err)
	f.CreatedAt = fromMS(at)
	return f, ok, err
}

// Unfollow forgets a priority's follower.
func (r Chat) Unfollow(ctx context.Context, priority int64) error {
	return r.exec(ctx, `DELETE FROM chat_priority_follows WHERE priority_id = ?`, priority)
}
