package chat

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"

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
	lines := append(append(integrationLines(h.Integrations), folderLines(h)...), modeLines(h.Modes)...)
	if len(lines) == 0 {
		return say("✅ All good")
	}
	return abi.ChatMessage{Lines: append([][]abi.ChatSpan{line(bold(fmt.Sprintf("%d things need a look", len(lines))))}, lines...)}
}

func integrationLines(list []integration) [][]abi.ChatSpan {
	var lines [][]abi.ChatSpan
	for _, i := range list {
		if i.Status == "ok" || i.Status == "disabled" {
			continue
		}
		l := line(plain(healthMark(i.Status)+" "), bold(i.Ref.Type+" "+i.Ref.Key), plain(": "+i.Status))
		if i.Message != "" {
			l = append(l, plain(" · "+i.Message))
		}
		lines = append(lines, l)
	}
	return lines
}

func folderLines(h healthView) [][]abi.ChatSpan {
	var lines [][]abi.ChatSpan
	for _, r := range h.RootFolders {
		if !r.Accessible || r.Problem != "" {
			lines = append(lines, line(plain("📁 "), bold(r.Path), plain(": "+cmp.Or(r.Problem, "not accessible"))))
		}
	}
	return lines
}

// modeLines name the media kinds in a mode other than active or disabled.
func modeLines(modes map[string]string) [][]abi.ChatSpan {
	var lines [][]abi.ChatSpan
	for _, k := range slices.Sorted(maps.Keys(modes)) {
		if mode := modes[k]; mode != "active" && mode != "disabled" {
			lines = append(lines, line(plain(fmt.Sprintf("ℹ️ %s runs in %s mode", kindNames[k], mode))))
		}
	}
	return lines
}

func healthMark(status string) string {
	if status == "degraded" {
		return "🟡"
	}
	return "🔴"
}
