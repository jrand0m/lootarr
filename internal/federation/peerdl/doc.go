// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package peerdl downloads a unit (a movie, an episode, an album) from a peer
// node: it reads the peer's manifest, fetches every file in 8 MiB range
// requests into a staging folder, resumes from the size of the partial file
// after an interruption, verifies size and SHA-256 of each file and only then
// moves it to its final name.
//
// The engine is a plain value over small interfaces: a Source (the peer, over
// HTTP in production), a Staging folder, a Sink that receives the progress and
// a Clock. It is the only writer of transfer progress and never writes
// outside its staging folder. Bandwidth and a daily time window limit when
// and how fast bytes move.
package peerdl
