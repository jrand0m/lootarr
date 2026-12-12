// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package logbook

import (
	"context"
	"log/slog"
	"slices"
)

// handler is the slog.Handler of a Book: it flattens and truncates a record,
// names its module and hands it to the book.
type handler struct {
	b      *Book
	fields []Field // from With, flattened
	group  string
	module string // an explicit module from With
}

func (h *handler) Enabled(_ context.Context, l slog.Level) bool { return l >= h.b.level }

func (h *handler) Handle(_ context.Context, r slog.Record) error {
	fields := slices.Clip(h.fields)
	r.Attrs(func(a slog.Attr) bool {
		fields = AppendFields(fields, h.group, []slog.Attr{a})
		return true
	})
	module, fields := takeModule(fields, h.module)
	if module == "" {
		module = h.b.moduleOf(r.PC)
	}
	msg, fields, cut := Truncate(r.Message, fields)
	l := &Line{At: r.Time.UTC(), Level: LevelOf(r.Level), Module: module, Message: msg, Fields: fields, Truncated: cut}
	if err := h.b.emit(r.Time, r.Level, l); err != nil {
		h.b.report(err)
	}
	return nil
}

func (h *handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	c := *h
	c.module, c.fields = takeModule(AppendFields(slices.Clip(h.fields), h.group, attrs), h.module)
	return &c
}

func (h *handler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	c := *h
	c.group = joinKey(h.group, name)
	return &c
}

// takeModule removes top-level module attributes; the last one wins over
// fallback.
func takeModule(fields []Field, fallback string) (string, []Field) {
	module := fallback
	out := fields[:0:0]
	for _, f := range fields {
		if s, ok := f.Value.(string); ok && f.Key == "module" {
			module = s
			continue
		}
		out = append(out, f)
	}
	return module, out
}
