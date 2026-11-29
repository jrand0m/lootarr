package chat

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/health"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// syncBuf is a goroutine-safe log sink.
type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) { s.mu.Lock(); defer s.mu.Unlock(); return s.b.Write(p) }
func (s *syncBuf) String() string              { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

// lockedReports is reports safe for the runner goroutines.
type lockedReports struct {
	mu   sync.Mutex
	list []health.Observation
}

func (r *lockedReports) Report(_ domain.IntegrationRef, o health.Observation) domain.IntegrationHealth {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.list = append(r.list, o)
	return domain.IntegrationHealth{}
}

// setupBot fails its first setups, then answers.
type setupBot struct {
	fakeBot
	failSetup int
	allowed   []int64
}

func (b *setupBot) Setup(context.Context) (abi.ChatSetup, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.failSetup > 0 {
		b.failSetup--
		return abi.ChatSetup{}, errors.New("broken settings")
	}
	return abi.ChatSetup{PollSeconds: 1, AllowedUsers: b.allowed}, nil
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal(what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestServiceRunsInstancesOffersPairingAndStops(t *testing.T) {
	st := openRepo(t)
	logs, rep := &syncBuf{}, &lockedReports{}
	s := New(Deps{Repo: st.Chat(), Tools: &fakeTools{}, Health: rep, Log: slog.New(slog.NewTextHandler(logs, nil)),
		Sleep: func(ctx context.Context, d time.Duration) error { return sleepCtx(ctx, time.Millisecond) }})
	ctx, cancel := context.WithCancel(context.Background())
	bot := &setupBot{failSetup: 1}
	s.Sync([]Instance{{Key: "phone", Bot: bot}}, true)
	if _, _, err := s.Pair(ctx, "phone"); !errors.Is(err, ErrNotRunning) {
		t.Fatal("pairing before start", err)
	}
	s.Start(ctx)
	eventually(t, "pairing code not logged", func() bool { return strings.Contains(logs.String(), "/pair ") })
	rep.mu.Lock()
	if len(rep.list) == 0 || rep.list[0].Class != "config" {
		t.Fatalf("setup failure not reported: %+v", rep.list)
	}
	rep.mu.Unlock()
	if p, ok, _ := st.Chat().Pairing(ctx, "phone"); !ok || !p.ExpiresAt.After(time.Now()) {
		t.Fatal("logged code is not stored")
	}
	code, exp, err := s.Pair(ctx, "phone")
	if err != nil || len(code) != 9 || exp.Sub(time.Now()) > pairingTTL {
		t.Fatal(code, exp, err)
	}
	if p, _, _ := st.Chat().Pairing(ctx, "phone"); !sameHash(p.Hash, codeHash(code)) {
		t.Fatal("new code does not replace the old one")
	}
	eventually(t, "not polling", func() bool { bot.mu.Lock(); defer bot.mu.Unlock(); return len(bot.polls) > 0 })

	rebuilt := &setupBot{allowed: []int64{1}}
	s.Sync([]Instance{{Key: "phone", Bot: rebuilt}}, true)
	eventually(t, "rebuilt instance not polling", func() bool { rebuilt.mu.Lock(); defer rebuilt.mu.Unlock(); return len(rebuilt.polls) > 0 })
	s.Sync(nil, true)
	if _, _, err := s.Pair(ctx, "phone"); !errors.Is(err, ErrNotRunning) {
		t.Fatal("removed instance still pairs")
	}
	_ = st.Chat().AddUser(ctx, "phone", 3, time.Now())
	if err := s.Forget(ctx, "phone"); err != nil {
		t.Fatal(err)
	}
	if u, _ := st.Chat().Users(ctx, "phone"); len(u) != 0 {
		t.Fatal(u)
	}
	cancel()
	s.Wait()
}

func TestNoCodeIsOfferedWhenSomeoneMayAlreadyUseTheBot(t *testing.T) {
	st := openRepo(t)
	logs := &syncBuf{}
	s := New(Deps{Repo: st.Chat(), Tools: &fakeTools{}, Health: &lockedReports{}, Log: slog.New(slog.NewTextHandler(logs, nil))})
	ctx := context.Background()
	s.offerPairing(ctx, "a", abi.ChatSetup{AllowedUsers: []int64{1}})
	_ = st.Chat().AddUser(ctx, "b", 2, time.Now())
	s.offerPairing(ctx, "b", abi.ChatSetup{})
	s.offerPairing(ctx, "c", abi.ChatSetup{}) // not running: Pair refuses, a warning is logged
	if strings.Contains(logs.String(), "/pair ") || !strings.Contains(logs.String(), "not running") {
		t.Fatal(logs.String())
	}
}

func TestARestartKeepsAnUnexpiredPairingCode(t *testing.T) {
	st := openRepo(t)
	logs := &syncBuf{}
	now := time.Date(2026, 11, 29, 14, 0, 0, 0, time.Local)
	s := New(Deps{Repo: st.Chat(), Tools: &fakeTools{}, Health: &lockedReports{}, Log: slog.New(slog.NewTextHandler(logs, nil)),
		Now: func() time.Time { return now }})
	ctx := context.Background()
	s.running["phone"] = &live{cancel: func() {}} // as if started
	_ = st.Chat().SetPairing(ctx, "phone", codeHash("ABCD-EFGH"), now.Add(7*time.Minute))

	s.offerPairing(ctx, "phone", abi.ChatSetup{})
	if p, _, _ := st.Chat().Pairing(ctx, "phone"); !sameHash(p.Hash, codeHash("ABCD-EFGH")) {
		t.Fatal("a restart replaced a live code")
	}
	if out := logs.String(); strings.Contains(out, "/pair ") || !strings.Contains(out, "a pairing code is active until 14:07") {
		t.Fatalf("%s", out)
	}

	now = now.Add(8 * time.Minute) // expired: a fresh one is made and logged
	s.offerPairing(ctx, "phone", abi.ChatSetup{})
	if p, _, _ := st.Chat().Pairing(ctx, "phone"); sameHash(p.Hash, codeHash("ABCD-EFGH")) || !strings.Contains(logs.String(), "/pair ") {
		t.Fatal("no new code after expiry")
	}
}
