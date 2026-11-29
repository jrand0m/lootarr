package main

import (
	"bytes"
	"context"
	"log/slog"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/chat"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/health"
	"github.com/jrand0m/lootarr/internal/httpx"
	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/internal/wasm"
	"github.com/jrand0m/lootarr/internal/wasm/wasmtest"
	"github.com/jrand0m/lootarr/plugins/telegram/fakebot"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// queueTools answers get_queue with one download and get_health with nothing wrong.
type queueTools struct{}

func (queueTools) Call(_ context.Context, _, tool string, _, out any) error {
	data := map[string]string{
		"get_queue":  `{"items":[{"title":"Dune <2021>","state":"downloading","progress":0.5,"speed":2000000,"eta":90}]}`,
		"get_health": `{"integrations":[]}`,
	}[tool]
	return jsonInto(data, out)
}

type logBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *logBuf) Write(p []byte) (int, error) { l.mu.Lock(); defer l.mu.Unlock(); return l.b.Write(p) }
func (l *logBuf) String() string              { l.mu.Lock(); defer l.mu.Unlock(); return l.b.String() }

type world struct {
	fake *fakebot.Server
	bot  plugin.Chatbot
	st   *store.Store
	reg  *health.Registry
	logs *logBuf
}

// newWorld loads the built module through the real host, bound to the fake
// Bot API through lootarr's shared outbound client.
func newWorld(t *testing.T) world {
	t.Helper()
	ctx := context.Background()
	fake := fakebot.New(token)
	fake.MaxWait = 3 * time.Second
	srv := httptest.NewServer(fake.Handler())
	t.Cleanup(srv.Close)
	logs := &logBuf{}
	log := slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	limits := wasm.DefaultLimits()
	limits.CallTimeout = 2 * time.Second // shorter than a long poll: the poll needs its own budget
	eng, err := wasm.NewEngine(wasm.Options{Limits: limits, CacheDir: wasmtest.CacheDir(), Log: log})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Close(ctx) })
	mod, err := eng.Load(ctx, wasmtest.Module(t, "./plugins/telegram"), nil)
	if err != nil {
		t.Fatal(err)
	}
	reg := health.New(nil, nil, nil)
	ref := domain.IntegrationRef{Type: "chatbot", Key: "phone"}
	client := httpx.New(httpx.Options{Reporter: reg, MaxRetries: -1})
	pool, err := mod.NewPool(wasm.Binding{Key: "phone", Settings: map[string]any{keyToken: token, keyAPIURL: srv.URL, keyPollSeconds: 2.0},
		HTTP: client.For(ref), Log: log})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Drain(ctx) })
	spec, _ := wasm.Spec(abi.KindChatbot)
	st, err := store.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return world{fake: fake, bot: spec.Adapter(wasm.NewHandle(pool)).(plugin.Chatbot), st: st, reg: reg, logs: logs}
}

func (w world) service() *chat.Service {
	return chat.New(chat.Deps{Repo: w.st.Chat(), Tools: queueTools{}, Health: w.reg, Log: slog.New(slog.NewTextHandler(w.logs, nil)),
		Sleep: func(ctx context.Context, d time.Duration) error { // keep backoffs short in tests
			t := time.NewTimer(min(d, 50*time.Millisecond))
			defer t.Stop()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-t.C:
				return nil
			}
		}})
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal(what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func sentTexts(f *fakebot.Server) []string {
	var out []string
	for _, s := range f.Sent() {
		out = append(out, s.Text)
	}
	return out
}

func TestALongPollOutlastsTheCallLimit(t *testing.T) {
	w := newWorld(t)
	if _, err := w.bot.Setup(context.Background()); err != nil { // a module instance is ready before timing
		t.Fatal(err)
	}
	start := time.Now()
	ups, err := w.bot.Poll(context.Background(), abi.ChatPollRequest{WaitSeconds: 3})
	if err != nil || len(ups) != 0 || time.Since(start) < 2500*time.Millisecond { // past the 2 s call limit
		t.Fatalf("%v %v after %s", ups, err, time.Since(start))
	}
}

func TestPairThenStatusThroughFaultsAndARestart(t *testing.T) {
	w := newWorld(t)
	ctx, cancel := context.WithCancel(context.Background())
	s := w.service()
	s.Sync([]chat.Instance{{Key: "phone", Bot: w.bot}}, true)
	s.Start(ctx)
	waitFor(t, "no pairing code logged", func() bool { return strings.Contains(w.logs.String(), "/pair ") })
	code, _, err := s.Pair(ctx, "phone")
	if err != nil {
		t.Fatal(err)
	}

	w.fake.Message(5, "/status") // not paired yet
	w.fake.Message(5, "/pair "+strings.ToLower(code))
	waitFor(t, "pairing not answered", func() bool { return len(w.fake.Sent()) >= 2 })
	got := sentTexts(w.fake)
	if !strings.Contains(got[0], "private") || !strings.HasPrefix(got[1], "<b>Paired ✅</b>") {
		t.Fatal(got)
	}

	// The connection misbehaves: a drop, a 5xx, a 429 with retry_after; the
	// command sent meanwhile is answered once, afterwards.
	w.fake.Fail(fakebot.Fault{Method: "getUpdates", Drop: true}, fakebot.Fault{Method: "getUpdates", Status: 502},
		fakebot.Fault{Method: "getUpdates", Status: 429, RetryAfter: 1})
	statusID := w.fake.Message(5, "/status")
	waitFor(t, "status not answered", func() bool { return len(w.fake.Sent()) >= 3 })
	status := sentTexts(w.fake)[2]
	if status != "<b>1 downloading · ⬇️ 2.0 MB/s</b>\n<b>Dune &lt;2021&gt;</b> · 50% · 2.0 MB/s · 1m · downloading" {
		t.Fatalf("%q", status)
	}
	cancel()
	s.Wait()

	// After a restart nothing is answered twice, and a repeated update id is ignored.
	sent := len(w.fake.Sent())
	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	s2 := w.service()
	s2.Sync([]chat.Instance{{Key: "phone", Bot: w.bot}}, true)
	s2.Start(ctx2)
	w.fake.Repeat(statusID, 5, "/status") // an id the cursor is already past
	w.fake.Message(5, "/start")
	waitFor(t, "start not answered", func() bool { return len(w.fake.Sent()) > sent })
	time.Sleep(300 * time.Millisecond)
	if after := sentTexts(w.fake)[sent:]; len(after) != 1 || !strings.Contains(after[0], "Hello") {
		t.Fatalf("after restart: %q\nall: %q\npolls %v status %d", after, sentTexts(w.fake), w.fake.Polls(), statusID)
	}
	cancel2()
	s2.Wait()

	all := w.logs.String()
	for _, h := range w.reg.List() {
		all += h.LastErrorMessage
	}
	if strings.Contains(all, token) || strings.Contains(all, "TEST-ONLY") {
		t.Fatal("the token leaked into logs or health")
	}
}

func TestARejectedTokenStopsPollingAndAsksTheOwner(t *testing.T) {
	w := newWorld(t)
	w.fake.Token = "other"
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := w.service()
	s.Sync([]chat.Instance{{Key: "phone", Bot: w.bot}}, true)
	s.Start(ctx)
	ref := domain.IntegrationRef{Type: "chatbot", Key: "phone"}
	waitFor(t, "auth not reported", func() bool {
		for _, h := range w.reg.List() {
			if h.Ref == ref && h.Status == domain.HealthActionNeeded {
				return true
			}
		}
		return false
	})
	n := len(w.fake.Polls())
	time.Sleep(300 * time.Millisecond)
	if len(w.fake.Polls()) != n {
		t.Fatal("still polling with a rejected token")
	}
	cancel()
	s.Wait()
}
