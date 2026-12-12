// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package main

import (
	"strings"
	"testing"
)

func TestArguments(t *testing.T) {
	cases := []struct {
		args string
		want options
		err  bool
	}{
		{args: "dir", want: options{dir: "dir", count: 5000, metadata: true}},
		{args: "dir 1", want: options{dir: "dir", count: 1, metadata: true}},
		{args: "-torrents 1000 -metadata=false dir 5000", want: options{dir: "dir", count: 5000, torrents: 1000}},
		{args: "-torrents 0 dir", want: options{dir: "dir", count: 5000, metadata: true}},
		{args: "", err: true},
		{args: "dir 1 2", err: true},
		{args: "dir 0", err: true},
		{args: "dir many", err: true},
		{args: "-torrents -1 dir", err: true},
		{args: "-unknown dir", err: true},
	}
	for _, c := range cases {
		got, err := parseArgs(strings.Fields(c.args))
		if (err != nil) != c.err || (!c.err && got != c.want) {
			t.Errorf("%q: %+v, %v", c.args, got, err)
		}
	}
}

func TestExitCodes(t *testing.T) {
	var out strings.Builder
	if c := exitCode([]string{"-torrents", "2", t.TempDir(), "2"}, &out); c != 0 || out.Len() != 0 {
		t.Fatalf("a fill: %d %q", c, out.String())
	}
	if c := exitCode([]string{t.TempDir() + "/bad\x00name"}, &out); c != 1 || !strings.HasPrefix(out.String(), "budgetfixture:") {
		t.Fatalf("a failed fill: %d %q", c, out.String())
	}
	out.Reset()
	if c := exitCode(nil, &out); c != 2 || !strings.HasPrefix(out.String(), "usage:") {
		t.Fatalf("no arguments: %d %q", c, out.String())
	}
}
