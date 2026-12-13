// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/sdk/go/abi"
)

func ref(typ, key string) map[string]string { return map[string]string{"type": typ, "key": key} }

func failingIndexer(key string) map[string]any {
	return map[string]any{"ref": ref("indexer", key), "status": "failing", "lastErrorMessage": "timeout"}
}

// healthTools answer get_health with report until a fix tool runs, then
// with after.
type healthTools struct {
	*fakeTools
	after map[string]any
}

func (h *healthTools) Call(ctx context.Context, client, tool string, args, out any) error {
	err := h.fakeTools.Call(ctx, client, tool, args, out)
	if dispatchers[tool] && h.after != nil {
		h.results["get_health"] = h.after
	}
	return err
}

var dispatchers = map[string]bool{"test_downloader": true, "test_indexer": true, "check_root_folders": true}

func healthConv(t *testing.T, report, after map[string]any) (*conv, *healthTools) {
	t.Helper()
	tools := &healthTools{fakeTools: &fakeTools{results: map[string]any{"get_health": report}}, after: after}
	c, _, _ := newConv(t, &fakeTools{}, 1)
	c.tools = tools
	return c, tools
}

func rows(m abi.ChatMessage) [][]string {
	var out [][]string
	for _, row := range m.Buttons {
		var r []string
		for _, b := range row {
			r = append(r, b.Label)
		}
		out = append(out, r)
	}
	return out
}

func lastLine(m abi.ChatMessage) []abi.ChatSpan { return m.Lines[len(m.Lines)-1] }

func TestHealthLinksToTheDeploymentOnlyWhenSomethingIsWrongAndAnAddressIsSet(t *testing.T) {
	const link = "https://example.invalid/lootarr/#/system/health"
	wait := map[string]any{"ref": ref("indexer", "slow"), "status": "backed_off", "nextRetryAt": t0.Add(time.Hour).Format(time.RFC3339)}
	for name, tc := range map[string]struct {
		report map[string]any
		want   bool
	}{
		"a problem and an address":    {map[string]any{"link": link, "integrations": []any{failingIndexer("x")}}, true},
		"a problem, no address":       {map[string]any{"integrations": []any{failingIndexer("x")}}, false},
		"all good with an address":    {map[string]any{"link": link, "integrations": []any{map[string]any{"ref": ref("indexer", "x"), "status": "ok"}}}, false},
		"only waits with an address":  {map[string]any{"link": link, "integrations": []any{wait}}, false},
		"only a mode with an address": {map[string]any{"link": link, "modes": map[string]string{"movie": "shadow"}}, true},
	} {
		c, _ := healthConv(t, tc.report, nil)
		m := said(t, c, "/health")
		l := lastLine(m)
		got := len(l) == 1 && l[0].Style == abi.StyleLink
		if got != tc.want {
			t.Errorf("%s: link %v, last line %+v", name, got, l)
		}
		if got && (l[0].URL != link || l[0].Text != "Open System › Health") {
			t.Errorf("%s: %+v", name, l[0])
		}
	}
	c, _ := healthConv(t, map[string]any{"link": "http://example.invalid:8090/#/system/health", "integrations": []any{failingIndexer("x")}}, nil)
	if l := lastLine(said(t, c, "/health")); l[0].Text != "http://example.invalid:8090/#/system/health" || l[0].URL != l[0].Text {
		t.Fatalf("an http address is shown as itself: %+v", l)
	}
}

func TestEveryProblemWithASafeFixGetsANumberedButton(t *testing.T) {
	until := t0.Add(time.Hour).Format(time.RFC3339)
	passed := t0.Add(-time.Minute).Format(time.RFC3339)
	report := map[string]any{
		"integrations": []any{
			failingIndexer("x"),
			map[string]any{"ref": ref("downloader", "qb"), "status": "degraded", "lastErrorClass": "timeout"},
			map[string]any{"ref": ref("indexer", "slow"), "status": "backed_off", "nextRetryAt": until},
			map[string]any{"ref": ref("indexer", "late"), "status": "backed_off", "lastErrorMessage": "rate limited", "nextRetryAt": passed},
			map[string]any{"ref": ref("downloader", "risky"), "status": "degraded", "lastErrorClass": "setup", "lastErrorMessage": "pre-allocation off"},
			map[string]any{"ref": ref("metadata", "tmdb"), "status": "failing"},
			map[string]any{"ref": ref("rootFolder", "/media/tv"), "status": "failing", "lastErrorMessage": "the folder is missing or not a directory"},
		},
		"rootFolders": []any{map[string]any{"path": "/media/tv", "accessible": false, "problem": "missing"},
			map[string]any{"path": "/ok", "accessible": true}},
		"modes": map[string]string{"movie": "shadow"},
	}
	c, _ := healthConv(t, report, nil)
	m := said(t, c, "/health")
	want := []string{"7 things need a look", "1. 💔 indexer x: failing · timeout", "2. 💛 downloader qb: degraded",
		"3. 💔 indexer late: backed_off · rate limited", "4. 💛 downloader risky: degraded · pre-allocation off",
		"5. 💔 metadata tmdb: failing", "6. 💔 /media/tv: missing", "7. ℹ️ movies runs in shadow mode"}
	if got := texts(m); !slices.Equal(got[:len(want)], want) || !strings.HasPrefix(got[len(want)], "⏳ indexer slow") || len(got) != len(want)+1 {
		t.Fatalf("got\n%s", strings.Join(got, "\n"))
	}
	if got := rows(m); len(got) != 1 || !slices.Equal(got[0], []string{"🔄 1", "🔄 2", "🔄 3", "🔄 6"}) {
		t.Fatalf("buttons %v", got)
	}
	dataFits(t, m)
}

func TestFixButtonsAreFourARowAndAtMostEight(t *testing.T) {
	var list []any
	for _, k := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i"} {
		list = append(list, failingIndexer(k))
	}
	c, _ := healthConv(t, map[string]any{"integrations": list}, nil)
	got := rows(said(t, c, "/health"))
	if len(got) != 2 || len(got[0]) != 4 || len(got[1]) != 4 || got[1][3] != "🔄 8" {
		t.Fatalf("%v", got)
	}
}

func TestAFixPressDispatchesWithItsReasonAndEditsInTheResult(t *testing.T) {
	report := map[string]any{"integrations": []any{failingIndexer("x"),
		map[string]any{"ref": ref("downloader", "qb"), "status": "degraded", "lastErrorMessage": "refused"}},
		"rootFolders": []any{map[string]any{"path": "/media/tv", "accessible": false}}, "link": "https://example.invalid/#/system/health"}
	fixedX := map[string]any{"integrations": []any{map[string]any{"ref": ref("downloader", "qb"), "status": "degraded", "lastErrorMessage": "refused"}},
		"rootFolders": []any{map[string]any{"path": "/media/tv", "accessible": false}}, "link": "https://example.invalid/#/system/health"}
	c, tools := healthConv(t, report, fixedX)
	m := tap(t, c, said(t, c, "/health"), "🔄 1")
	got := texts(m)
	if got[0] != "✅ indexer x: fixed" || got[1] != "2 things need a look" || got[2] != "1. 💛 downloader qb: degraded · refused" {
		t.Fatalf("got\n%s", strings.Join(got, "\n"))
	}
	if l := lastLine(m); l[0].Style != abi.StyleLink {
		t.Fatal("the edit keeps the link")
	}
	if a := tools.args["test_indexer"]; len(a) != 1 || a[0]["indexer"] != "x" || a[0]["reason"] != "Health message: indexer x: timeout" {
		t.Fatalf("%v", a)
	}

	c, tools = healthConv(t, report, report)
	m = tap(t, c, said(t, c, "/health"), "🔄 2")
	if got := texts(m)[0]; got != "❌ downloader qb: still failing · refused" {
		t.Fatal(got)
	}
	if a := tools.args["test_downloader"]; len(a) != 1 || a[0]["downloader"] != "qb" || a[0]["reason"] != "Health message: downloader qb: refused" {
		t.Fatalf("%v", a)
	}
	m = tap(t, c, m, "🔄 3")
	if got := texts(m)[0]; got != "❌ /media/tv: still failing · not accessible" {
		t.Fatal(got)
	}
	if a := tools.args["check_root_folders"]; len(a) != 1 || a[0]["reason"] != "Health message: /media/tv: not accessible" || len(a[0]) != 1 {
		t.Fatalf("%v", a)
	}

	c, tools = healthConv(t, report, report)
	tools.errs = map[string]error{"test_indexer": errors.New("timeout: no answer")}
	m = tap(t, c, said(t, c, "/health"), "🔄 1")
	if got := texts(m)[0]; got != "❌ indexer x: still failing · timeout: no answer." {
		t.Fatal(got)
	}
	c, tools = healthConv(t, report, fixedX)
	tools.errs = map[string]error{"test_indexer": errors.New("no indexer x")}
	if got := texts(tap(t, c, said(t, c, "/health"), "🔄 1"))[0]; got != "❌ indexer x: no indexer x." {
		t.Fatal("a tool error wins over a list without it:", got)
	}
}

func TestAFixIsMatchedByTypeAndKeyTogether(t *testing.T) {
	sameKey := map[string]any{"ref": ref("downloader", "x"), "status": "degraded", "lastErrorMessage": "refused"}
	report := map[string]any{"integrations": []any{failingIndexer("x"), failingIndexer("y"), sameKey}}
	after := map[string]any{"integrations": []any{failingIndexer("y"), sameKey}}
	c, _ := healthConv(t, report, after)
	if got := texts(tap(t, c, said(t, c, "/health"), "🔄 1"))[0]; got != "✅ indexer x: fixed" {
		t.Fatal("another indexer or another x is not the one pressed:", got)
	}
}

func TestAFixPressWhenHealthCannotBeReadAfterwards(t *testing.T) {
	report := map[string]any{"integrations": []any{failingIndexer("x")}}
	c, tools := healthConv(t, report, nil)
	m := said(t, c, "/health")
	tools.errs = map[string]error{"get_health": errors.New("busy")}
	if got := texts(tap(t, c, m, "🔄 1")); !slices.Equal(got, []string{"✅ indexer x: checked", "⚠️ Cannot read lootarr's health right now: busy."}) {
		t.Fatalf("%q", got)
	}
	tools.errs["test_indexer"] = errors.New("refused")
	if got := texts(tap(t, c, m, "🔄 1"))[0]; got != "❌ indexer x: refused." {
		t.Fatal(got)
	}
}

func TestAStrangersFixPressIsRefusedAndDispatchesNothing(t *testing.T) {
	c, tools := healthConv(t, map[string]any{"integrations": []any{failingIndexer("x")}}, nil)
	m := said(t, c, "/health")
	u := press(t, m, "🔄 1", 1)
	u.UserID, u.ChatID = 9, 9
	o, err := c.handle(context.Background(), u)
	if err != nil || len(o.replies) != 0 || o.ack == nil || o.ack.Text != "This bot is private." {
		t.Fatalf("%+v %v", o, err)
	}
	c.setup.AllowedUsers = []int64{1, 9}
	o, _ = c.handle(context.Background(), u)
	if o.ack == nil || o.ack.Text != goneButton {
		t.Fatalf("another user's button: %+v", o.ack)
	}
	if len(tools.args["test_indexer"]) != 0 {
		t.Fatal("dispatched")
	}
}
