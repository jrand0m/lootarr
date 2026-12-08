// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/federation/crdt"
	"github.com/jrand0m/lootarr/internal/movies"
	"github.com/jrand0m/lootarr/internal/music"
	"github.com/jrand0m/lootarr/internal/tv"
)

// apply brings the library to the replicated state of an item, only
// through the media services and never by deleting anything: a new item is
// added (and queued for its first search), changed fields are written, a
// replicated removal unmonitors (in grow-only mode removals stay where they
// were made: one received is merged but not applied). Every write runs under a federation change
// origin naming the node the change came from. It returns the new
// baseline: the values written, never a re-read (worker).
func (s *Service) apply(ctx context.Context, lib library, key crdt.ItemKey, b baseline, cur Projection, doc crdt.Item) baseline {
	next := s.carry(b, cur)
	want, ok := Desire(doc, s.rules(key.Kind()))
	if !ok || !cur.Present && s.leftOut(doc) {
		return next
	}
	a := applier{s: s, lib: lib, key: key, doc: doc, want: want}
	a.ctx, a.origin = s.originCtx(ctx, doc)
	removable := len(b.dots) > 0 && s.node.mode == crdt.ObservedRemove
	return a.act(ctx, next, removable, cur)
}

// carry is the baseline before anything is written: the live library item.
func (s *Service) carry(b baseline, cur Projection) baseline {
	next := b
	next.suppressed = s.suppressed(b, cur)
	if cur.Present {
		next.localID, next.fields = cur.LocalID, cur.Fields
	} else {
		next.localID, next.dots = 0, nil
	}
	return next
}

// act adds, edits or unmonitors the item; removable says a replicated
// removal may unmonitor it (the library reflected some add of it and
// removals replicate).
func (a applier) act(ctx context.Context, next baseline, removable bool, cur Projection) baseline {
	switch {
	case a.want.Present && !cur.Present && !next.suppressed:
		return a.add(ctx, next)
	case a.want.Present && cur.Present:
		return a.fields(next, cur, false)
	case !a.want.Present && cur.Present && removable:
		return a.removal(ctx, next, cur)
	}
	return next
}

// suppressed: in grow-only mode an item removed here stays removed here
// until it is added here again.
func (s *Service) suppressed(b baseline, cur Projection) bool {
	switch {
	case cur.Present:
		return false
	case b.localID != 0:
		return s.node.mode == crdt.GrowOnly
	}
	return b.suppressed
}

// applier applies one item.
type applier struct {
	s      *Service
	ctx    context.Context // carries the federation change origin
	origin string
	lib    library
	key    crdt.ItemKey
	doc    crdt.Item
	want   Desired
}

func (a applier) add(ctx context.Context, next baseline) baseline {
	added, err := a.lib.add(a.ctx, a.key, a.want)
	if err != nil {
		next.applyErr = err.Error()
		return next
	}
	next.localID, next.fields, next.applyErr = added.LocalID, added.Fields, ""
	a.s.warnErr("queue search", a.s.queueFirstSearch(ctx, a.key, a.doc), "item", a.key.String())
	return a.fields(next, added, true)
}

func (a applier) fields(next baseline, cur Projection, added bool) baseline {
	changes, pending := Plan(a.want, cur)
	written, err := a.lib.write(a.ctx, cur, changes, a.want.Fields)
	next.fields, next.pending, next.dots, next.applyErr = overlay(cur.Fields, written), pending, liveDots(a.doc), errText(err)
	ops := slices.Sorted(maps.Keys(written))
	if added {
		ops = nil
	}
	if _, profile := written[fProfile]; a.want.Fallback != "" && (added || profile) {
		ops = append(ops, a.want.Fallback)
	}
	a.applied(next.localID, ops)
	return next
}

func (a applier) removal(ctx context.Context, next baseline, cur Projection) baseline {
	off := Desired{Fields: Fields{fMonitored: jsonOf(false)}}
	changes, _ := Plan(off, cur)
	written, err := a.lib.write(a.ctx, cur, changes, off.Fields)
	next.fields, next.dots, next.applyErr = overlay(cur.Fields, written), nil, errText(err)
	a.s.warnErr("drop search", a.s.dropSearch(ctx, a.key), "item", a.key.String())
	a.applied(next.localID, []string{"remove"})
	return next
}

// applied records in History a peer's change applied to the library.
func (a applier) applied(localID int64, ops []string) {
	if len(ops) == 0 {
		return
	}
	actor, _ := domain.ChangeOriginOf(a.ctx)
	_, _ = a.s.d.Bus.Publish(domain.Event{Type: domain.EvFederationApplied, Actor: actor.Actor, Kind: a.key.Kind(),
		Items: []domain.EventItem{{Ref: libraryRef(a.key.Kind(), localID), Title: a.key.String()}},
		Data:  domain.FederationAppliedData{ItemKey: a.key.String(), OriginNode: a.origin, OriginName: a.s.nodeName(a.origin), Ops: ops}})
}

func overlay(base, top Fields) Fields {
	out := maps.Clone(base)
	if out == nil {
		out = Fields{}
	}
	maps.Copy(out, top)
	return out
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// liveDots are the add tags that keep the item present, in order.
func liveDots(it crdt.Item) []crdt.Dot {
	var out []crdt.Dot
	for d := range it.Adds {
		if _, gone := it.Removed[d]; !gone {
			out = append(out, d)
		}
	}
	slices.SortFunc(out, crdt.Dot.Compare)
	return out
}

// rules are this node's apply rules for kind.
func (s *Service) rules(kind domain.MediaKind) ApplyRules {
	return ApplyRules{Mode: s.d.Modes.Of(kind), Tags: s.d.Config().Apply[kind], Default: s.d.Profiles.Default(kind),
		Profile: func(key string) bool { return s.d.Profiles.Known(kind, key) }}
}

// originCtx carries the federation change origin: the node whose received
// change is applied, else the one with the newest stamp in the document.
// History names that node.
func (s *Service) originCtx(ctx context.Context, doc crdt.Item) (context.Context, string) {
	node, _ := ctx.Value(writerKey{}).(string)
	if node == "" {
		node = newestStamp(doc).Node
	}
	o := domain.ChangeOrigin{Actor: "federation:" + s.nodeName(node), Origin: originFederation, Node: node}
	return domain.WithChangeOrigin(ctx, o), node
}

// nodeName is a node's display name: this node's or a peer's configured
// name, else its id.
func (s *Service) nodeName(id string) string {
	cfg := s.d.Config()
	name := cfg.Peers[id].Name
	if id == s.node.id {
		name = cfg.Node.Name
	}
	if name == "" {
		return id
	}
	return name
}

// ── per-kind writes ─────────────────────────────────────────────────────────

// take decodes changes[f] into *dst and records it as written.
func take[T any](changes, written Fields, f string, dst **T) {
	v, ok := changes[f]
	if !ok {
		return
	}
	var x T
	if json.Unmarshal(v, &x) == nil {
		*dst, written[f] = &x, v
	}
}

func valueOf[T any](f Fields, name string) T {
	var v T
	_ = json.Unmarshal(f[name], &v)
	return v
}

// childrenSet lists the changed child fields with a prefix and suffix,
// grouped by their boolean value, with the children's ids.
func childrenSet(changes Fields, prefix, suffix string) map[bool][]string {
	out := map[bool][]string{}
	for _, f := range slices.Sorted(maps.Keys(changes)) {
		if strings.HasPrefix(f, prefix) && strings.HasSuffix(f, suffix) {
			var on bool
			if json.Unmarshal(changes[f], &on) == nil {
				out[on] = append(out[on], f)
			}
		}
	}
	return out
}

func refsOf(have Projection, fields []string) []int64 {
	out := make([]int64, len(fields))
	for i, f := range fields {
		out[i] = have.refs[f]
	}
	return out
}

func markAll(written Fields, fields []string, v json.RawMessage) {
	for _, f := range fields {
		written[f] = v
	}
}

func (l movieLib) add(ctx context.Context, key crdt.ItemKey, want Desired) (Projection, error) {
	tmdb, _ := strconv.ParseInt(key.ID(), 10, 64)
	req := movies.AddRequest{TMDBID: tmdb, ProfileKey: valueOf[string](want.Fields, fProfile),
		MinAvailability: valueOf[string](want.Fields, fMinAvailability)}
	take(want.Fields, Fields{}, fMonitored, &req.Monitored)
	m, _, err := l.m.Add(ctx, req)
	if err != nil {
		return Projection{}, err
	}
	return movieProjection(m), nil
}

func (l movieLib) write(ctx context.Context, have Projection, changes, _ Fields) (Fields, error) {
	var p movies.Patch
	written := Fields{}
	take(changes, written, fMonitored, &p.Monitored)
	take(changes, written, fProfile, &p.ProfileKey)
	take(changes, written, fMinAvailability, &p.MinAvailability)
	if len(written) == 0 {
		return nil, nil
	}
	_, err := l.m.Update(ctx, have.LocalID, p)
	if err != nil {
		return nil, err
	}
	return written, nil
}

func (l tvLib) add(ctx context.Context, key crdt.ItemKey, want Desired) (Projection, error) {
	tmdb, _ := strconv.ParseInt(key.ID(), 10, 64)
	s, _, err := l.t.Add(ctx, tv.AddRequest{TMDBID: tmdb, ProfileKey: valueOf[string](want.Fields, fProfile), Monitor: "none",
		MonitorNew: valueOf[string](want.Fields, fMonitorNew)})
	if err != nil {
		return Projection{}, err
	}
	return l.read(ctx, s.ID)
}

func (l tvLib) write(ctx context.Context, have Projection, changes, want Fields) (Fields, error) {
	var p tv.Patch
	written := Fields{}
	take(changes, written, fMonitored, &p.Monitored)
	take(changes, written, fProfile, &p.ProfileKey)
	take(changes, written, fMonitorNew, &p.MonitorNew)
	if len(written) > 0 {
		if _, err := l.t.Update(ctx, have.LocalID, p); err != nil {
			return nil, err
		}
	}
	eps := Fields{}
	for f, v := range changes {
		if strings.HasPrefix(f, "episode.") {
			eps[f] = v
		}
	}
	if err := l.seasons(ctx, have, changes, want, written, eps); err != nil {
		return written, err
	}
	return written, l.episodes(ctx, have, eps, written)
}

// seasons sets each changed season. The service sets every episode of the
// season with it: those are written too, and the ones that should differ
// from their season are set again afterwards (added to eps).
func (l tvLib) seasons(ctx context.Context, have Projection, changes, want, written, eps Fields) error {
	for on, fields := range childrenSet(changes, "season.", ".monitored") {
		for _, f := range fields {
			n := have.refs[f]
			if err := l.t.SetSeasonMonitored(ctx, have.LocalID, int(n), on); err != nil {
				return err
			}
			written[f] = changes[f]
			for _, e := range episodesOf(have, int(n)) {
				written[e] = jsonOf(on)
				if w, ok := want[e]; ok && !bytes.Equal(w, written[e]) {
					eps[e] = w
				}
			}
		}
	}
	return nil
}

func episodesOf(have Projection, season int) []string {
	prefix := "episode.S" + pad2(season) + "E"
	var out []string
	for f := range have.Fields {
		if strings.HasPrefix(f, prefix) {
			out = append(out, f)
		}
	}
	return out
}

func pad2(n int) string {
	s := strconv.Itoa(n)
	if len(s) < 2 {
		return "0" + s
	}
	return s
}

func (l tvLib) episodes(ctx context.Context, have Projection, changes, written Fields) error {
	for on, fields := range childrenSet(changes, "episode.", ".monitored") {
		if _, err := l.t.SetEpisodesMonitored(ctx, refsOf(have, fields), on); err != nil {
			return err
		}
		markAll(written, fields, jsonOf(on))
	}
	return nil
}

func (l musicLib) add(ctx context.Context, key crdt.ItemKey, want Desired) (Projection, error) {
	a, _, err := l.m.Add(ctx, music.AddRequest{MBID: key.ID(), ProfileKey: valueOf[string](want.Fields, fProfile), Monitor: "none",
		MonitorNew: valueOf[string](want.Fields, fMonitorNew)})
	if err != nil {
		return Projection{}, err
	}
	return l.read(ctx, a.ID)
}

func (l musicLib) write(ctx context.Context, have Projection, changes, _ Fields) (Fields, error) {
	var p music.Patch
	written := Fields{}
	take(changes, written, fMonitored, &p.Monitored)
	take(changes, written, fProfile, &p.ProfileKey)
	take(changes, written, fMonitorNew, &p.MonitorNew)
	if len(written) > 0 {
		if _, err := l.m.Update(ctx, have.LocalID, p); err != nil {
			return nil, err
		}
	}
	for on, fields := range childrenSet(changes, "album.", ".monitored") {
		if _, err := l.m.SetAlbumsMonitored(ctx, refsOf(have, fields), on); err != nil {
			return written, err
		}
		markAll(written, fields, jsonOf(on))
	}
	return written, l.editions(ctx, have, changes, written)
}

func (l musicLib) editions(ctx context.Context, have Projection, changes, written Fields) error {
	for _, f := range slices.Sorted(maps.Keys(changes)) {
		if !strings.HasPrefix(f, "album.") || !strings.HasSuffix(f, ".edition") {
			continue
		}
		var edition string
		if json.Unmarshal(changes[f], &edition) != nil {
			continue
		}
		if err := l.m.SetEditionLock(ctx, have.refs[f], edition); err != nil {
			return err
		}
		written[f] = changes[f]
	}
	return nil
}

// ApplyPending retries the items the library could not take: failed adds
// and fields waiting for seasons, episodes or albums. An item that still
// fails stays pending and does not hold back the others.
func (s *Service) ApplyPending(ctx context.Context) error {
	rows, err := s.d.Store.ObservedAll(ctx)
	if err != nil {
		return err
	}
	for _, o := range rows {
		k, err := crdt.ParseItemKey(o.ItemKey)
		if err != nil || !waiting(o) {
			continue
		}
		err = s.do(ctx, CmdApplyPending, func(ctx context.Context) error { return s.process(ctx, k, nil) })
		switch {
		case errors.Is(err, ErrStopped) || ctx.Err() != nil:
			return err
		case err != nil:
			s.d.Log.Warn("federation: retry", "item", o.ItemKey, "err", err)
		}
	}
	return nil
}
