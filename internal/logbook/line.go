// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package logbook is lootarr's logger: every line goes to stderr and a
// size-capped rotating file, the most recent ones stay in memory for the
// web UI, and live tails receive new lines only while one is open.
package logbook

import (
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Level is the severity of a line.
type Level int8

const (
	Debug Level = iota
	Info
	Warn
	Error
)

var levelNames = [...]string{"debug", "info", "warn", "error"}

func (l Level) String() string { return levelNames[l] }

// ParseLevel reads a level name.
func ParseLevel(s string) (Level, bool) {
	for i, n := range levelNames {
		if n == s {
			return Level(i), true
		}
	}
	return Debug, false
}

// LevelOf maps a slog level: below info is debug, above warn is error.
func LevelOf(l slog.Level) Level {
	switch {
	case l < slog.LevelInfo:
		return Debug
	case l < slog.LevelWarn:
		return Info
	case l == slog.LevelWarn:
		return Warn
	}
	return Error
}

// Field is one key and value of a line; the value is a string, int64,
// float64 or bool.
type Field struct {
	Key   string
	Value any
}

// Line is one log line as the web UI shows it.
type Line struct {
	Seq       uint64
	At        time.Time
	Level     Level
	Module    string
	Message   string
	Fields    []Field
	Truncated bool
}

// MaxLineBytes caps a line's message and fields together.
const MaxLineBytes = 64 << 10

// TruncMark ends every value that was shortened.
const TruncMark = "…[truncated]"

// Filter selects lines.
type Filter struct {
	MinLevel Level
	Module   string
	Text     string // case-insensitive, in the message, the module or key=value
	Since    uint64 // only lines after this sequence number
	Limit    int    // the newest this many; 0 = all
}

// Match reports whether l passes the level, module and text filters.
func (f Filter) Match(l *Line) bool {
	if l.Level < f.MinLevel || (f.Module != "" && l.Module != f.Module) {
		return false
	}
	return f.Text == "" || l.contains(strings.ToLower(f.Text))
}

func (l *Line) contains(text string) bool {
	if strings.Contains(strings.ToLower(l.Message), text) || strings.Contains(strings.ToLower(l.Module), text) {
		return true
	}
	for _, f := range l.Fields {
		if strings.Contains(strings.ToLower(f.Key+"="+valueString(f.Value)), text) {
			return true
		}
	}
	return false
}

// Cost is what a line counts against the memory cap of recent lines.
func Cost(l *Line) int {
	return lineSize(l.Message, l.Fields) + len(l.Module) + 96 + 32*len(l.Fields)
}

func lineSize(msg string, fields []Field) int {
	n := len(msg)
	for _, f := range fields {
		n += len(f.Key) + valueLen(f.Value)
	}
	return n
}

func valueLen(v any) int {
	if s, ok := v.(string); ok {
		return len(s)
	}
	var buf [32]byte
	return len(appendScalar(buf[:0], v))
}

func valueString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return string(appendScalar(nil, v))
}

// appendScalar writes a non-string value as JSON.
func appendScalar(b []byte, v any) []byte {
	switch x := v.(type) {
	case int64:
		return strconv.AppendInt(b, x, 10)
	case float64:
		return strconv.AppendFloat(b, x, 'g', -1, 64)
	case bool:
		return strconv.AppendBool(b, x)
	}
	return fmt.Append(b, v)
}

// Truncate shortens a line whose message and fields pass MaxLineBytes: the
// message and the string values shrink in proportion, each ending in
// TruncMark. The caller's fields are left as they are.
func Truncate(msg string, fields []Field) (string, []Field, bool) {
	size := lineSize(msg, fields)
	if size <= MaxLineBytes {
		return msg, fields, false
	}
	strs := cuttable(msg)
	for _, f := range fields {
		strs += cuttable(f.Value)
	}
	budget := MaxLineBytes - (size - strs) // below 0 when the rest alone passes the cap; shorten keeps none then
	out := make([]Field, len(fields))
	for i, f := range fields {
		out[i] = f
		if s, ok := shortenable(f.Value); ok {
			out[i].Value = shorten(s, budget, strs)
		}
	}
	if s, ok := shortenable(msg); ok {
		msg = shorten(s, budget, strs)
	}
	return msg, out, true
}

// cuttable is the length of a string long enough to shorten, else 0: short
// strings stay whole.
func cuttable(v any) int {
	if s, ok := shortenable(v); ok {
		return len(s)
	}
	return 0
}

// shortenable is a string value long enough to shorten.
func shortenable(v any) (string, bool) {
	s, ok := v.(string)
	return s, ok && len(s) > 2*len(TruncMark)
}

// shorten cuts s to its share of budget out of total.
func shorten(s string, budget, total int) string {
	keep := max(len(s)*budget/total-len(TruncMark), 0)
	for keep > 0 && !utf8.RuneStart(s[keep]) {
		keep--
	}
	return s[:keep] + TruncMark
}

// ModuleOf names the module of a function: its package, or server for the
// main program (named main, or by its path under cmd/ in test builds).
func ModuleOf(fn string) string {
	fn, _, _ = strings.Cut(fn, "[")
	if strings.Contains(fn, "/cmd/") {
		return "server"
	}
	fn = fn[strings.LastIndexByte(fn, '/')+1:]
	fn, _, _ = strings.Cut(fn, ".")
	if fn == "" || fn == "main" {
		return "server"
	}
	return fn
}

// AppendFields flattens attributes into fields: groups become group.key and
// values become strings, int64, float64 or bool.
func AppendFields(out []Field, prefix string, attrs []slog.Attr) []Field {
	for _, a := range attrs {
		v := a.Value.Resolve()
		if a.Key == "" && v.Kind() != slog.KindGroup {
			continue
		}
		key := joinKey(prefix, a.Key)
		if v.Kind() == slog.KindGroup {
			out = AppendFields(out, key, v.Group())
			continue
		}
		out = append(out, Field{Key: key, Value: scalar(v)})
	}
	return out
}

func joinKey(prefix, key string) string {
	if prefix == "" || key == "" {
		return prefix + key
	}
	return prefix + "." + key
}

func scalar(v slog.Value) any {
	switch v.Kind() {
	case slog.KindString:
		return v.String()
	case slog.KindInt64:
		return v.Int64()
	case slog.KindUint64:
		return uintValue(v.Uint64())
	case slog.KindFloat64:
		return v.Float64()
	case slog.KindBool:
		return v.Bool()
	case slog.KindDuration:
		return v.Duration().String()
	case slog.KindTime:
		return v.Time().UTC().Format(time.RFC3339Nano)
	}
	return anyString(v.Any())
}

func uintValue(u uint64) any {
	if u > 1<<63-1 {
		return strconv.FormatUint(u, 10)
	}
	return int64(u)
}

func anyString(v any) string {
	if err, ok := v.(error); ok {
		return err.Error()
	}
	return fmt.Sprint(v)
}

// AppendJSON writes the line in the shape the API and the live tail serve.
func (l *Line) AppendJSON(b []byte) []byte {
	b = strconv.AppendUint(append(b, `{"seq":`...), l.Seq, 10)
	b = l.At.UTC().AppendFormat(append(b, `,"at":"`...), "2006-01-02T15:04:05.000Z07:00")
	b = append(append(append(b, `","level":"`...), l.Level.String()...), '"')
	b = appendString(append(b, `,"module":`...), l.Module)
	b = appendString(append(b, `,"message":`...), l.Message)
	b = append(b, `,"fields":{`...)
	for i, f := range l.Fields {
		if i > 0 {
			b = append(b, ',')
		}
		b = append(appendString(b, f.Key), ':')
		b = appendValue(b, f.Value)
	}
	b = append(b, '}')
	if l.Truncated {
		b = append(b, `,"truncated":true`...)
	}
	return append(b, '}')
}

func appendValue(b []byte, v any) []byte {
	if s, ok := v.(string); ok {
		return appendString(b, s)
	}
	return appendScalar(b, v)
}

const hexDigits = "0123456789abcdef"

// appendString writes s as a JSON string without allocating; invalid UTF-8
// becomes U+FFFD.
func appendString(b []byte, s string) []byte {
	b = append(b, '"')
	for i := 0; i < len(s); {
		c := s[i]
		if c >= utf8.RuneSelf {
			r, n := utf8.DecodeRuneInString(s[i:])
			b = appendRune(b, r, n)
			i += n
			continue
		}
		b = appendASCII(b, c)
		i++
	}
	return append(b, '"')
}

func appendRune(b []byte, r rune, n int) []byte {
	switch {
	case r == utf8.RuneError && n == 1:
		return append(b, `\ufffd`...)
	case r == '\u2028' || r == '\u2029':
		return append(append(b, `\u202`...), hexDigits[r&0xf])
	}
	return utf8.AppendRune(b, r)
}

func appendASCII(b []byte, c byte) []byte {
	switch {
	case c == '"' || c == '\\':
		return append(b, '\\', c)
	case c == '\n':
		return append(b, '\\', 'n')
	case c == '\r':
		return append(b, '\\', 'r')
	case c == '\t':
		return append(b, '\\', 't')
	case c < 0x20:
		return append(b, '\\', 'u', '0', '0', hexDigits[c>>4], hexDigits[c&0xf])
	}
	return append(b, c)
}
