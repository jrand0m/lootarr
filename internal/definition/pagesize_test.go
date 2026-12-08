// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package definition

import (
	"strings"
	"testing"
)

func TestPageSize(t *testing.T) {
	if d := mustParse(t, jsonDef); d.Search.PageSize != 0 {
		t.Errorf("unset page size = %d", d.Search.PageSize)
	}
	src := strings.Replace(jsonDef, "search:\n  requests:", "search:\n  pageSize: 100\n  requests:", 1)
	if d := mustParse(t, src); d.Search.PageSize != 100 {
		t.Errorf("page size = %d", d.Search.PageSize)
	}
	for _, n := range []string{"-1", "501"} {
		bad := strings.Replace(jsonDef, "search:\n  requests:", "search:\n  pageSize: "+n+"\n  requests:", 1)
		probs := Problems(func() error { _, err := Parse([]byte(bad)); return err }())
		if len(probs) != 1 || probs[0].Path != "search.pageSize" {
			t.Errorf("pageSize %s: %v", n, probs)
		}
	}
	for _, n := range []string{"1", "500"} {
		ok := strings.Replace(jsonDef, "search:\n  requests:", "search:\n  pageSize: "+n+"\n  requests:", 1)
		mustParse(t, ok)
	}
}
