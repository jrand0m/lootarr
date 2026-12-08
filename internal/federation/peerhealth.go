// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"context"
	"fmt"
	"time"

	"github.com/jrand0m/lootarr/internal/health"
)

// A peer that is out of reach is retried quietly: it reaches Health only
// once the outage has lasted longer than the alert threshold, with the
// last error and how much it has not received. A problem only the owner
// can fix (configuration, credentials, identity, an unreadable answer) is
// reported at once.

// transient are the classes of failures that heal by themselves.
var transient = map[string]bool{health.ClassUnreachable: true, health.ClassTimeout: true,
	health.ClassServerError: true, health.ClassRateLimited: true}

// reportFailure reports a failed round with peer to Health when it is
// due: at once, or for a transient failure once the outage is longer than
// the alert threshold.
func (s *Service) reportFailure(ctx context.Context, peer string, err error, outage time.Duration) {
	class := classOf(err)
	if !transient[class] {
		s.d.Health.Fail(PeerRef(peer), class, err.Error())
		return
	}
	if outage < s.d.Config().AlertAfter {
		return
	}
	s.d.Health.Fail(PeerRef(peer), class, s.outageText(ctx, peer, err, outage))
}

// outageText is the last error with how long the peer has been out of
// reach and how many changes it lacks.
func (s *Service) outageText(ctx context.Context, peer string, err error, outage time.Duration) string {
	text := fmt.Sprintf("%s (out of reach for %s", err, outage.Round(time.Minute))
	if n, lerr := s.lag(ctx, peer); lerr == nil {
		text += fmt.Sprintf("; %s not delivered", changesText(n))
	}
	return text + ")"
}

// changesText counts changes: "1 change", "2 changes".
func changesText(n int) string {
	noun := "changes"
	if n == 1 {
		noun = "change"
	}
	return fmt.Sprintf("%d %s", n, noun)
}
