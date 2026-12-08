// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package fedtest

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jrand0m/lootarr/internal/domain"
)

// The TV and music fakes keep parent records (a series, an artist) by id,
// each with its children (episodes, albums); these helpers hold what the
// two do alike. Each one that reads takes the library lock itself.

// recOf is the parent record with id, or notFound; call it holding the lock.
func recOf[R any](recs map[int64]*R, id int64, notFound error) (*R, error) {
	if r, ok := recs[id]; ok {
		return r, nil
	}
	return nil, notFound
}

// readRec is fn of the parent record with id, or notFound.
func readRec[R, T any](l *Library, recs map[int64]*R, id int64, notFound error, fn func(*R) T) (T, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	r, err := recOf(recs, id, notFound)
	if err != nil {
		var zero T
		return zero, err
	}
	return fn(r), nil
}

// findChild is the first child of any parent record that matches, or notFound.
func findChild[R, C any](l *Library, recs map[int64]*R, children func(*R) []C, match func(C) bool, notFound error) (C, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, r := range recs {
		if i := slices.IndexFunc(children(r), match); i >= 0 {
			return children(r)[i], nil
		}
	}
	var zero C
	return zero, notFound
}

// findValue is the first value of a record that pick accepts.
func findValue[R, V any](l *Library, recs map[int64]R, pick func(R) (V, bool)) (V, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, r := range recs {
		if v, ok := pick(r); ok {
			return v, true
		}
	}
	var zero V
	return zero, false
}

// eachByID visits the value of every record in id order, outside the lock.
func eachByID[R, V any](l *Library, recs map[int64]R, value func(R) V, id func(V) int64, fn func(V) error) error {
	l.mu.Lock()
	list := make([]V, 0, len(recs))
	for _, r := range recs {
		list = append(list, value(r))
	}
	l.mu.Unlock()
	slices.SortFunc(list, func(a, b V) int { return cmp.Compare(id(a), id(b)) })
	for _, v := range list {
		if err := fn(v); err != nil {
			return err
		}
	}
	return nil
}

// remove deletes a record as its owner would (op names the write, as
// "tv.delete") and publishes item.deleted.
func remove[R any](ctx context.Context, l *Library, recs map[int64]R, id int64, op string, kind domain.MediaKind, item func(R) domain.EventItem) {
	l.mu.Lock()
	r := recs[id]
	delete(recs, id)
	l.write(ctx, "%s %d", op, id)
	l.mu.Unlock()
	l.emit(ctx, false, domain.EvItemDeleted, kind, []domain.EventItem{item(r)}, domain.ItemEventData{Origin: "user"})
}

// update applies a patch to the parent record with id (op names the write,
// as "tv.update") and publishes item.updated with what changed.
func update[R any, V interface{ EventItem() domain.EventItem }](ctx context.Context, l *Library, recs map[int64]*R, id int64,
	notFound error, op string, kind domain.MediaKind, apply func(*R) (V, domain.ItemEventData)) (V, error) {
	l.mu.Lock()
	r, err := recOf(recs, id, notFound)
	if err != nil {
		l.mu.Unlock()
		var zero V
		return zero, err
	}
	v, data := apply(r)
	fed := l.write(ctx, "%s %d %s", op, id, strings.Join(data.Changed, " "))
	l.mu.Unlock()
	l.emit(ctx, fed, domain.EvItemUpdated, kind, []domain.EventItem{v.EventItem()}, data)
	return v, nil
}

// patch is what a series patch and an artist patch both change.
type patch struct {
	Monitored              *bool
	ProfileKey, MonitorNew *string
	Tags                   *[]string
}

// owned are the patchable fields of a series or an artist.
type owned struct {
	monitored  *bool
	profileKey *string
	monitorNew func(string)
	tags       *[]string
}

// apply sets the fields the patch carries and reports the event data: the
// monitored state after it and what changed.
func (p patch) apply(f owned) domain.ItemEventData {
	var changed []string
	if p.Monitored != nil {
		*f.monitored = *p.Monitored
		changed = append(changed, fmt.Sprintf("monitored=%v", *p.Monitored))
	}
	if p.ProfileKey != nil {
		*f.profileKey = *p.ProfileKey
		changed = append(changed, "profile="+*p.ProfileKey)
	}
	if p.MonitorNew != nil {
		f.monitorNew(*p.MonitorNew)
		changed = append(changed, "monitorNew="+*p.MonitorNew)
	}
	if p.Tags != nil {
		*f.tags = slices.Clone(*p.Tags)
		changed = append(changed, "tags="+strings.Join(*p.Tags, ","))
	}
	return domain.ItemEventData{Monitored: *f.monitored, Changed: changed}
}
