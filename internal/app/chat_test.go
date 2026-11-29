package app

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/events"
	"github.com/jrand0m/lootarr/internal/health"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/scheduler"
	"github.com/jrand0m/lootarr/internal/testkit"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// quietBot is an in-process chat bot that never receives anything.
type quietBot struct {
	polls atomic.Int32
	sent  atomic.Int32
}

func (b *quietBot) Test(context.Context) error { return nil }
func (b *quietBot) Setup(context.Context) (abi.ChatSetup, error) {
	return abi.ChatSetup{PollSeconds: 1, AllowedUsers: []int64{1}, Notify: []string{abi.NotifyGrab}}, nil
}
func (b *quietBot) Poll(ctx context.Context, _ abi.ChatPollRequest) ([]abi.ChatUpdate, error) {
	b.polls.Add(1)
	<-ctx.Done()
	return nil, ctx.Err()
}
func (b *quietBot) Send(context.Context, abi.ChatSendRequest) (int64, error) {
	b.sent.Add(1)
	return 1, nil
}
func (b *quietBot) Answer(context.Context, abi.ChatAnswerRequest) error { return nil }

func TestChatBotInstancesRunAndPairFromTheSettingsAction(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	bot := &quietBot{}
	reg := registry()
	reg.MustRegister(plugin.Registration{Manifest: plugin.Manifest{ID: "xbot", Kind: plugin.KindChatbot, APIVersion: plugin.APIVersion},
		New: func(plugin.Instance) (any, error) { return bot, nil }})
	cfg := testConfig(t.TempDir())
	cfg.Instances["chatbots"] = map[domain.ObjectKey]config.Instance{"phone": {Section: "chatbots", Key: "phone", Type: "xbot", Enabled: true}}
	bus := events.New()
	defer bus.Close()
	jobs := scheduler.New(scheduler.Options{})
	a, err := New(ctx, Deps{Config: func() *config.Config { return cfg }, Store: testkit.Store(t), Bus: bus, Health: health.New(bus, nil, nil),
		Jobs: jobs, HTTP: httpFor{}, Plugins: reg, UIClients: func() int { return 0 }, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	if res, ok, _ := a.chatAction(ctx, "xbot", ChatActionPair, "chatbots.phone"); !ok || res.Outcome != abi.OutcomeFail {
		t.Fatalf("pairing before start: %+v", res)
	}
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for bot.polls.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if bot.polls.Load() == 0 {
		t.Fatal("instance not polling")
	}
	// a grab is sent to the bot's users through the bus
	_, _ = bus.Publish(domain.Event{Type: domain.EvGrabSent, Items: []domain.EventItem{{Title: "Dune"}}})
	for bot.sent.Load() == 0 && time.Now().Before(deadline.Add(5*time.Second)) {
		time.Sleep(5 * time.Millisecond)
	}
	if bot.sent.Load() == 0 {
		t.Fatal("grab notification not sent")
	}
	res, ok, err := a.chatAction(ctx, "xbot", ChatActionPair, "chatbots.phone")
	if !ok || err != nil || res.Outcome != abi.OutcomeOK || !strings.Contains(res.Text, "/pair ") || !strings.Contains(res.Text, "10 minutes") {
		t.Fatalf("%+v %v", res, err)
	}
	if res, ok, err := a.chatAction(ctx, "xbot", ChatActionForget, "chatbots.phone"); !ok || err != nil || res.Outcome != abi.OutcomeOK {
		t.Fatalf("%+v %v", res, err)
	}
	for _, c := range [][2]string{{"test", "chatbots.phone"}, {ChatActionPair, "downloadClients.a"}, {ChatActionPair, ""}} {
		if _, ok, _ := a.chatAction(ctx, "xbot", c[0], c[1]); ok {
			t.Errorf("%v answered by the host", c)
		}
	}
	cancel()
	a.Close()
}
