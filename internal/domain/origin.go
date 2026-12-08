// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package domain

import "context"

// ChangeOrigin says who made a change to a library item: the event actor,
// the item origin, and the node a replicated change came from.
type ChangeOrigin struct{ Actor, Origin, Node string }

type originKey struct{}

// WithChangeOrigin returns a context whose item changes carry o.
func WithChangeOrigin(ctx context.Context, o ChangeOrigin) context.Context {
	return context.WithValue(ctx, originKey{}, o)
}

// ChangeOriginOf returns the origin set on ctx; without one it is a user
// change (ok false).
func ChangeOriginOf(ctx context.Context) (ChangeOrigin, bool) {
	if o, ok := ctx.Value(originKey{}).(ChangeOrigin); ok {
		return o, true
	}
	return ChangeOrigin{Actor: "user", Origin: "user"}, false
}

// ApplyOrigin stamps an item event with the origin on ctx. Without one the
// actor and data stay as the caller made them.
func ApplyOrigin(ctx context.Context, actor string, d ItemEventData) (string, ItemEventData) {
	o, ok := ChangeOriginOf(ctx)
	if !ok {
		return actor, d
	}
	d.Origin, d.Node = o.Origin, o.Node
	return o.Actor, d
}

// ItemEvent is an item event of kind, stamped with the origin on ctx as
// ApplyOrigin does.
func ItemEvent(ctx context.Context, t EventType, kind MediaKind, actor string, items []EventItem, d ItemEventData) Event {
	actor, d = ApplyOrigin(ctx, actor, d)
	return Event{Type: t, Actor: actor, Kind: kind, Items: items, Data: d}
}
