// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package mcp

import (
	"context"
	"encoding/json"
	"fmt"
)

// KeyHost marks calls a lootarr feature makes in-process (a chat bot).
const KeyHost Key = "host"

// Invoke runs one tool in-process for a lootarr feature that authorises its
// own callers (a chat bot allows only its paired users). The MCP key scope,
// mcp.enabled, the tool allow-list and the per-key rate limit do not apply;
// a tool that changes anything, or re-tests an integration, is recorded in
// History under client, as any MCP call is. Other reads are not recorded.
func (s *Service) Invoke(ctx context.Context, client, name string, args json.RawMessage) (Result, error) {
	t, ok := s.byName[name]
	if !ok {
		return Result{}, fmt.Errorf("lootarr has no %s action in this setup", name)
	}
	res, err := t.Run(withCaller(ctx, client), args)
	if t.Write || t.Audit {
		sess := &Session{key: KeyHost, client: client}
		s.audit(sess, callParams{Name: name, Arguments: args}, outcomeOf(err), err)
	}
	if err != nil {
		return res, fmt.Errorf("%s", errText(err))
	}
	return res, nil
}
