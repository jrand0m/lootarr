// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package e2e runs the built Telegram module through lootarr's module host
// and chat service against the fake Bot API: faults, restarts, a flaky
// network and button round trips. It is kept apart from the module's unit
// tests, which stay fast.
package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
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

// The module's setting keys and a test-only token (never a real one).
const (
	token           = "123456:TEST-ONLY-NOT-A-REAL-TOKEN"
	keyToken        = "token"
	keyAPIURL       = "apiUrl"
	keyAllowedUsers = "allowedUsers"
	keyPollSeconds  = "pollSeconds"
)

func jsonInto(data string, out any) error { return json.Unmarshal([]byte(data), out) }

// queueTools answers list_client_torrents with one movie lootarr manages
// and one torrent of someone else's.
type queueTools struct{}

func (queueTools) Call(_ context.Context, _, tool string, _, out any) error {
	data := map[string]string{
		"find_media":     `{"candidates":[{"kind":"movie","title":"Dune","year":2021,"ids":{"tmdb":"438631"}}]}`,
		"list_profiles":  `{"profiles":[{"key":"hd","name":"HD"},{"key":"uhd","name":"4K"}]}`,
		"request_movie":  `{"title":"Dune","created":true}`,
		"search_library": `{"items":[{"kind":"movie","id":3,"title":"Dune","year":2021}]}`,
		"cancel_request": `{"removedDownloads":0}`,
		"get_health":     `{"integrations":[]}`,
		"list_client_torrents": `{"items":[{"name":"Dune <2021>","state":"downloading","progress":0.5,"speed":2000000,"eta":90,"kind":"movie"},` +
			`{"name":"debian.iso","state":"seeding","progress":1,"upSpeed":30000}],"total":2,"counts":{"downloading":1,"seeding":1},` +
			`"downSpeed":2000000,"upSpeed":30000}`,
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
	fake := fakebot.New(token)
	fake.MaxWait = 6 * time.Second
	srv := httptest.NewServer(fake.Handler())
	t.Cleanup(srv.Close)
	return buildWorld(t, fake, srv.URL, nil, nil)
}

// buildWorld loads the module bound to apiURL through lootarr's shared
// client over transport (nil = the default) with extra settings.
func buildWorld(t *testing.T, fake *fakebot.Server, apiURL string, transport http.RoundTripper, extra map[string]any) world {
	t.Helper()
	ctx := context.Background()
	logs := &logBuf{}
	log := slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	limits := wasm.DefaultLimits()
	limits.CallTimeout = 4 * time.Second // shorter than a long poll: the poll needs its own budget
	eng, err := wasm.NewEngine(wasm.Options{Limits: limits, CacheDir: wasmtest.CacheDir(), Log: log, Compiler: true})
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
	client := httpx.New(httpx.Options{Reporter: reg, MaxRetries: -1, Transport: transport})
	settings := map[string]any{keyToken: token, keyAPIURL: apiURL, keyPollSeconds: 2.0}
	for k, v := range extra {
		settings[k] = v
	}
	pool, err := mod.NewPool(wasm.Binding{Key: "phone", Settings: settings, HTTP: client.For(ref), Log: log})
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

func (w world) service() *chat.Service { return w.serviceScaled(0) }

// serviceScaled divides every backoff by scale (0 caps them at 50 ms).
func (w world) serviceScaled(scale time.Duration) *chat.Service {
	return w.serviceOf(queueTools{}, scale)
}

// serviceOf is the chat service over tools.
func (w world) serviceOf(tools chat.Tools, scale time.Duration) *chat.Service {
	return chat.New(chat.Deps{Repo: w.st.Chat(), Tools: tools, Health: w.reg, Log: slog.New(slog.NewTextHandler(w.logs, nil)),
		Sleep: func(ctx context.Context, d time.Duration) error { // keep backoffs short in tests
			wait := min(d, 50*time.Millisecond)
			if scale > 0 {
				wait = d / scale
			}
			t := time.NewTimer(wait)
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
	deadline := time.Now().Add(60 * time.Second) // generous: these run beside other packages' tests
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
	ups, err := w.bot.Poll(context.Background(), abi.ChatPollRequest{WaitSeconds: 5})
	if err != nil || len(ups) != 0 || time.Since(start) < 4500*time.Millisecond { // past the 4 s call limit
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
	if status != "<b>1 downloading · 1 seeding · ↓ 2.0 MB/s · ↑ 30 kB/s</b>\n🎬 <b>Dune &lt;2021&gt;</b> · 50% · 2.0 MB/s · 1m · downloading\n"+
		"<b>debian.iso</b> · 100% · ↑ 30 kB/s · seeding" {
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

// A poll cut off by its budget while waiting for the network says which
// budget it had, counts as a network timeout (no warning, no cool-down of
// the module), and the next poll works.
func TestAPollCutOffWaitingForTheNetworkIsANetworkTimeout(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	if _, err := w.bot.Setup(ctx); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		w.fake.Fail(fakebot.Fault{Method: "getUpdates", Delay: 9 * time.Second})
		_, err := w.bot.Poll(ctx, abi.ChatPollRequest{WaitSeconds: 1})
		if plugin.ClassOf(err) != plugin.ClassTimeout || !strings.Contains(err.Error(), "5s") || !strings.Contains(err.Error(), "network") {
			t.Fatalf("poll %d: %v", i, err)
		}
	}
	if _, err := w.bot.Poll(ctx, abi.ChatPollRequest{WaitSeconds: 0}); err != nil {
		t.Fatalf("the module was put in a cool-down by network timeouts: %v", err)
	}
	if strings.Contains(w.logs.String(), "level=WARN") {
		t.Fatalf("network timeouts logged as warnings:\n%s", w.logs.String())
	}
}

// flakyListener drops or stalls new connections: while flaky, two of three
// are closed at once or held silent past the client's TLS handshake
// timeout; while down, all are.
type flakyListener struct {
	net.Listener
	flaky, down atomic.Bool
	n           atomic.Int64
}

func (l *flakyListener) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		i := l.n.Add(1)
		switch {
		case l.down.Load() || (l.flaky.Load() && i%3 == 1):
			_ = c.Close() // a dropped connect
		case l.flaky.Load() && i%3 == 2:
			go func() { time.Sleep(1500 * time.Millisecond); _ = c.Close() }() // a TLS handshake that never finishes
		default:
			return c, nil
		}
	}
}

func TestAFlakyNetworkLosesNothingAndRecoversQuickly(t *testing.T) {
	fake := fakebot.New(token)
	fake.MaxWait = time.Second
	srv := httptest.NewUnstartedServer(fake.Handler())
	ln := &flakyListener{Listener: srv.Listener}
	srv.Listener = ln
	srv.StartTLS()
	t.Cleanup(srv.Close)
	tr := srv.Client().Transport.(*http.Transport).Clone()
	tr.DisableKeepAlives = true // every request makes a new connection, as after a network change
	tr.TLSHandshakeTimeout = time.Second
	w := buildWorld(t, fake, srv.URL, tr, map[string]any{keyAllowedUsers: []any{5.0}, keyPollSeconds: 1.0})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := w.serviceScaled(40) // a minute of backoff passes in 1.5 s
	s.Sync([]chat.Instance{{Key: "phone", Bot: w.bot}}, true)
	s.Start(ctx)

	ln.flaky.Store(true)
	for i := 0; i < 3; i++ {
		w.fake.Message(5, "/status")
	}
	waitFor(t, "commands lost on a flaky network", func() bool { return len(w.fake.Sent()) >= 3 })

	ln.down.Store(true) // a full outage: the bot goes offline
	ref := domain.IntegrationRef{Type: "chatbot", Key: "phone"}
	waitFor(t, "not offline in health", func() bool {
		for _, h := range w.reg.List() {
			if h.Ref == ref && h.Status == domain.HealthFailing {
				return true
			}
		}
		return false
	})
	time.Sleep(6 * time.Second) // four scaled minutes: the backoff has long reached its cap
	w.fake.Message(5, "/start")
	ln.down.Store(false)
	ln.flaky.Store(false)
	back := time.Now()
	waitFor(t, "no answer after the network came back", func() bool { return len(w.fake.Sent()) >= 4 })
	if took := time.Since(back); took > 4500*time.Millisecond { // the old 5 min cap would need 7.5 s here
		t.Fatalf("recovered after %s; the scaled cap is 1.5 s", took)
	}
	sent := sentTexts(w.fake)
	if len(sent) != 4 || !strings.Contains(sent[3], "Hello") {
		t.Fatalf("each command answered once: %q", sent)
	}
	cancel()
	s.Wait()
}

// buttonOf finds a button's data on the last message the fake holds.
func buttonOf(t *testing.T, f *fakebot.Server, label string) (msgID int64, data string) {
	t.Helper()
	sent := f.Sent()
	last := sent[len(sent)-1]
	for _, row := range last.Buttons {
		for _, b := range row {
			if b.Text == label {
				return last.MessageID, b.Data
			}
		}
	}
	t.Fatalf("no button %q on %+v", label, last)
	return 0, ""
}

// Search, pick a profile and add, then remove with a confirmation, through
// the built module and the fake Bot API: buttons arrive as callback queries,
// are acknowledged and edit their message in place.
func TestSearchAddAndRemoveWithButtons(t *testing.T) {
	w := newWorld(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_ = w.st.Chat().AddUser(ctx, "phone", 5, time.Now())
	s := w.service()
	s.Sync([]chat.Instance{{Key: "phone", Bot: w.bot}}, true)
	s.Start(ctx)
	count := func(n int) func() bool { return func() bool { return len(w.fake.Sent()) >= n } }

	w.fake.Message(5, "/movie dune")
	waitFor(t, "no results", count(1))
	msg, data := buttonOf(t, w.fake, "🎬 Dune (2021)")
	if len(data) > 64 {
		t.Fatalf("button data is %d bytes", len(data))
	}
	w.fake.Button(5, msg, data)
	waitFor(t, "no profile picker", count(2))
	_, data = buttonOf(t, w.fake, "4K")
	w.fake.Button(5, msg, data)
	waitFor(t, "not added", count(3))
	added := w.fake.Sent()[2]
	if !added.Edited || added.MessageID != msg || !strings.HasPrefix(added.Text, "<b>✅ Added Dune (2021)</b>") {
		t.Fatalf("%+v", added)
	}
	waitFor(t, "buttons not acknowledged", func() bool { return len(w.fake.Answers()) >= 2 })

	w.fake.Message(5, "/remove dune")
	waitFor(t, "no library matches", count(4))
	msg, data = buttonOf(t, w.fake, "🎬 Dune (2021)")
	w.fake.Button(5, msg, data)
	waitFor(t, "no confirmation", count(5))
	_, data = buttonOf(t, w.fake, "Remove, keep files")
	w.fake.Button(5, msg, data)
	w.fake.Button(5, msg, data) // pressed twice
	waitFor(t, "not removed", count(6))
	waitFor(t, "second press not acknowledged", func() bool { return len(w.fake.Answers()) >= 5 })
	time.Sleep(200 * time.Millisecond)
	sent := w.fake.Sent()
	if len(sent) != 6 || !strings.HasPrefix(sent[5].Text, "<b>🗑 Removed Dune (2021)</b>") {
		t.Fatalf("%d messages, last %+v", len(sent), sent[len(sent)-1])
	}
	if a := w.fake.Answers(); a[len(a)-1].Text != "Already done." {
		t.Fatalf("%+v", a)
	}
	cancel()
	s.Wait()
}
