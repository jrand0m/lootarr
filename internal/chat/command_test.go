// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import "testing"

func TestParseCommand(t *testing.T) {
	cases := map[string]command{
		"/start": {name: "start"}, " /Pair@lootbot  abcd-efgh ": {name: "pair", arg: "abcd-efgh"},
		"/movie dune part two": {name: "movie", arg: "dune part two"},
	}
	for in, want := range cases {
		if got, ok := parseCommand(in); !ok || got != want {
			t.Errorf("%q → %+v %v", in, got, ok)
		}
	}
	for _, in := range []string{"hello", "", "/", "/@bot x"} {
		if _, ok := parseCommand(in); ok {
			t.Errorf("%q parsed", in)
		}
	}
}
