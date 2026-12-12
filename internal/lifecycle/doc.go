// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package lifecycle holds the pure rules of a torrent's life after lootarr
// sees it in a download client: where it stands (Phase), what its magnet and
// metadata say, whether its files are in the library (Judge), which files may
// be deleted when it is removed (Dispose), when the regular sync removes it
// (Decide), how the one-time cleanup groups the torrents a client lists
// (Groups) and which archived torrent to offer when a library file goes
// missing (ChooseOffer). It does no I/O and reads no clock: the time comes in
// as a parameter.
package lifecycle
