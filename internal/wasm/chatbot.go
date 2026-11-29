package wasm

import (
	"context"
	"time"

	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// Chatbot makes a chat-bot module look like a built-in chat bot.
type Chatbot struct{ h *Handle }

var _ plugin.Chatbot = (*Chatbot)(nil)

// ModuleHandle implements Handled.
func (c *Chatbot) ModuleHandle() *Handle { return c.h }

// Close drains the instance.
func (c *Chatbot) Close() error { return c.h.Close() }

// Test implements plugin.Tester.
func (c *Chatbot) Test(ctx context.Context) error { return c.h.Test(ctx) }

// Setup implements plugin.Chatbot.
func (c *Chatbot) Setup(ctx context.Context) (abi.ChatSetup, error) {
	var s abi.ChatSetup
	err := c.h.Call(ctx, abi.OpChatSetup, struct{}{}, &s)
	return s, err
}

// Poll implements plugin.Chatbot: the call may run for the wait it asks for
// on top of the call limit, since the module waits inside one request.
func (c *Chatbot) Poll(ctx context.Context, req abi.ChatPollRequest) ([]abi.ChatUpdate, error) {
	var r abi.ChatPollResponse
	wait := time.Duration(max(req.WaitSeconds, 0)) * time.Second
	err := c.h.Pool().CallWithin(ctx, abi.OpChatPoll, wait+c.h.Pool().m.Limits.CallTimeout, req, &r)
	return r.Updates, err
}

// Send implements plugin.Chatbot.
func (c *Chatbot) Send(ctx context.Context, req abi.ChatSendRequest) (int64, error) {
	var r abi.ChatSendResponse
	err := c.h.Call(ctx, abi.OpChatSend, req, &r)
	return r.MessageID, err
}

// Answer implements plugin.Chatbot.
func (c *Chatbot) Answer(ctx context.Context, req abi.ChatAnswerRequest) error {
	return c.h.Call(ctx, abi.OpChatAnswer, req, nil)
}
