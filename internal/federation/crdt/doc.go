// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package crdt is the pure replicated state shared between lootarr nodes.
//
// Each shared item (a movie, a series, an artist) is one document: an add-wins
// set of add tags (dots) with removed tags, last-writer-wins registers for its
// settings, and last-writer-wins download hints per unit and quality. Every
// local change is a small document of its own (a delta) stamped with a dot
// (origin, media kind, counter) and a hybrid logical clock. The origin is the
// node and the incarnation of its store, so a node that lost its store never
// issues a dot it issued before; the clock names the node alone.
//
// Join merges two documents. It is commutative, associative and idempotent,
// so duplicated, reordered and relayed deltas and full-state transfers all
// end in the same state. It takes the receiver's causal context (the version
// vector of everything it has seen, joined with its compaction floors): an
// incoming add tag the context covers but the document no longer holds was
// removed and compacted here, and is dropped instead of coming back.
//
// Counters and version vectors are kept per stream (origin and kind), so a
// node that shares only some kinds still sees gap-free streams and can relay
// them.
//
// Grow-only mode uses the same documents: it differs only in never producing
// removals. An item is present when some add tag is not removed, in both
// modes, so a mode switch never changes what is present.
//
// Dump writes the observable state in a canonical form: two nodes that agree
// write the same bytes, whatever the order and timing of their merges and
// compactions.
//
// Nothing here does I/O; storage and transport live in the parent package.
package crdt
