// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package plex

import (
	"context"
	"errors"
)

// ErrPairingUnavailable is returned until the plex.tv PIN flow is built; pasting a token works now.
var ErrPairingUnavailable = errors.New("plex PIN pairing is not available yet; paste a token")

// StartPinPairing is the `pinPairing` setup flow.
//
// TODO: Plex PIN pairing flow (plex.tv PIN request and poll) is not built; until then pasting a token is the only way to pair.
func (s *Server) StartPinPairing(context.Context) error { return ErrPairingUnavailable }
