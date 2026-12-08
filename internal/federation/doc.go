// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package federation shares wanted lists between lootarr instances.
//
// Every shared item (a movie, a series, an artist) is one replicated
// document (package crdt). A node captures its own library changes by
// comparing what its media services report with the values it last saw or
// wrote (the observed baseline), turns the differences into small changes
// (deltas), logs them and sends them to the peers that share the item's
// kind. Changes received from peers are joined into the documents and
// applied to the library only through the movie, TV and music services:
// adds, monitoring and profile edits, never a delete. A replicated removal
// only unmonitors.
//
// One worker goroutine owns every replication table and runs every write:
// capturing a local change, merging received changes, applying them, the
// bookkeeping of a sync round, the paced search queue. Per item it always
// captures local changes first, then applies what is pending, then merges
// and applies what arrived, and finally records the values it wrote as the
// new baseline. Changes applied from a peer carry a federation change origin,
// so History names the node they came from and they are never captured back.
//
// Peers talk over an authenticated HTTP API under /federation/v1: a hello
// that exchanges version vectors, a pull of the changes a node lacks, and a
// push of local changes shortly after they happen. Anti-entropy runs once per
// sync interval; nothing else wakes while idle.
//
// A replicated item that becomes wanted here is searched once, after a wait
// for a peer's download hint and within a per-hour pace, so a large shared
// library never floods the indexers.
package federation
