package chat

import (
	"context"
	"fmt"
	"sort"

	"github.com/jrand0m/lootarr/sdk/go/abi"
)

func (c *conv) health(ctx context.Context, u abi.ChatUpdate, _ string) (outcome, error) {
	var h healthView
	if err := c.call(ctx, "get_health", map[string]any{}, &h); err != nil {
		return answer(u.ChatID, say("Cannot read lootarr's health right now: "+toolError(err))), nil
	}
	return answer(u.ChatID, healthMessage(h)), nil
}

// healthMessage lists what is not fine: integrations not OK, root folder
// problems, media kinds that are not active; one line when all is good.
func healthMessage(h healthView) abi.ChatMessage {
	var lines [][]abi.ChatSpan
	for _, i := range h.Integrations {
		if i.Status == "ok" || i.Status == "disabled" {
			continue
		}
		l := line(plain(healthMark(i.Status)+" "), bold(i.Ref.Type+" "+i.Ref.Key), plain(": "+i.Status))
		if i.Message != "" {
			l = append(l, plain(" · "+i.Message))
		}
		lines = append(lines, l)
	}
	for _, r := range h.RootFolders {
		if !r.Accessible || r.Problem != "" {
			lines = append(lines, line(plain("📁 "), bold(r.Path), plain(": "+orDefault(r.Problem, "not accessible"))))
		}
	}
	kinds := make([]string, 0, len(h.Modes))
	for k := range h.Modes {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	for _, k := range kinds {
		if mode := h.Modes[k]; mode != "active" && mode != "disabled" {
			lines = append(lines, line(plain(fmt.Sprintf("ℹ️ %s runs in %s mode", kindNames[k], mode))))
		}
	}
	if len(lines) == 0 {
		return say("✅ All good")
	}
	return abi.ChatMessage{Lines: append([][]abi.ChatSpan{line(bold(fmt.Sprintf("%d things need a look", len(lines))))}, lines...)}
}

func healthMark(status string) string {
	if status == "degraded" {
		return "🟡"
	}
	return "🔴"
}

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}
