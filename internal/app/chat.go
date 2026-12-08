// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/chat"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/instances"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// Settings actions of a chat-bot instance that lootarr answers itself.
const (
	ChatActionPair   = "pair"
	ChatActionForget = "unpair"
)

// chatTools runs the assistant tools for the chat bots.
type chatTools struct{ a *App }

func (t chatTools) Call(ctx context.Context, client, tool string, args, out any) error {
	raw, err := json.Marshal(args)
	if err != nil {
		return err
	}
	res, err := t.a.MCP.Invoke(ctx, client, tool, raw)
	if err != nil {
		return err
	}
	b, err := json.Marshal(res.Data)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}

// chatImages reads the pictures of chat messages through the artwork cache.
type chatImages struct{ a *App }

func (i chatImages) Photo(ctx context.Context, source string) ([]byte, error) {
	return i.a.Images.Bytes(ctx, domain.ArtPoster, source)
}

func (a *App) newChat() *chat.Service {
	return chat.New(chat.Deps{Repo: a.d.Store.Chat(), Tools: chatTools{a}, Health: a.d.Health, Images: chatImages{a}, Log: a.d.Log})
}

// syncChat hands the running chat-bot instances to the chat service.
func (a *App) syncChat() {
	var list []chat.Instance
	for _, n := range instances.Of[plugin.Chatbot](a.Instances, plugin.KindChatbot) {
		list = append(list, chat.Instance{Key: string(n.Key), Bot: n.Impl})
	}
	a.Chat.Sync(list, true)
}

// chatAction answers the pairing actions of a configured chat-bot instance
// ("chatbots.<key>"); other actions go to the module.
func (a *App) chatAction(ctx context.Context, _, action, instance string) (abi.ActionResult, bool, error) {
	section, key, _ := strings.Cut(instance, ".")
	if section != plugin.KindChatbot.Section() || key == "" || a.Chat == nil {
		return abi.ActionResult{}, false, nil
	}
	switch action {
	case ChatActionPair:
		code, expires, err := a.Chat.Pair(ctx, key)
		if err != nil {
			return abi.ActionResult{Outcome: abi.OutcomeFail, Text: err.Error()}, true, nil
		}
		return abi.ActionResult{Outcome: abi.OutcomeOK, Text: fmt.Sprintf(
			"Send this to the bot within %d minutes: /pair %s\nThe code works once; pressing the button again replaces it.",
			int(time.Until(expires).Round(time.Minute).Minutes()), code)}, true, nil
	case ChatActionForget:
		if err := a.Chat.Forget(ctx, key); err != nil {
			return abi.ActionResult{}, true, err
		}
		return abi.ActionResult{Outcome: abi.OutcomeOK, Text: "Paired users are forgotten; users listed in the configuration can still use the bot."}, true, nil
	}
	return abi.ActionResult{}, false, nil
}
