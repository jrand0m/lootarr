// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAPathNumberIsPositiveOrZeroWhenAllowed(t *testing.T) {
	cases := []struct {
		value  string
		zeroOK bool
		want   int64
		ok     bool
	}{
		{"7", false, 7, true},
		{"1", false, 1, true},
		{"0", true, 0, true},
		{"0", false, 0, false},
		{"-1", true, 0, false},
		{"x", true, 0, false},
	}
	for _, c := range cases {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.SetPathValue("n", c.value)
		w := httptest.NewRecorder()
		got, ok := PathInt(w, r, "n", c.zeroOK)
		if got != c.want || ok != c.ok {
			t.Errorf("%q zeroOK %v: %d %v", c.value, c.zeroOK, got, ok)
		}
		if want := map[bool]int{true: http.StatusOK, false: http.StatusBadRequest}[ok]; w.Code != want {
			t.Errorf("%q: status %d", c.value, w.Code)
		}
		if !ok && !strings.Contains(w.Body.String(), `"n must be a positive number"`) {
			t.Errorf("%q: body %s", c.value, w.Body)
		}
	}
}

func TestNonNilListsNoneInsteadOfNull(t *testing.T) {
	if got := NonNil[int](nil); got == nil || len(got) != 0 {
		t.Fatalf("nil: %#v", got)
	}
	if got := NonNil([]int{1, 2}); len(got) != 2 || got[1] != 2 {
		t.Fatalf("kept: %v", got)
	}
}
