// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package instances

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/config"
	"github.com/jrand0m/lootarr/internal/health"
	"github.com/jrand0m/lootarr/internal/plugin"
)

type probed struct {
	test   func(context.Context) error
	closed bool
}

func (p *probed) Test(ctx context.Context) error { return p.test(ctx) }
func (p *probed) Close() error                   { p.closed = true; return nil }

type panicky struct{}

func (panicky) Test(context.Context) error { panic("boom") }

func probeManager(impl any, gotDoer *plugin.HTTPDoer) (*Manager, *health.Registry) {
	reg := plugin.NewRegistry()
	reg.MustRegister(plugin.Registration{Manifest: plugin.Manifest{ID: "dl", Kind: plugin.KindDownloader, APIVersion: plugin.APIVersion},
		New: func(inst plugin.Instance) (any, error) {
			if inst.Settings.String("fail") != "" {
				return nil, errors.New("bad settings")
			}
			*gotDoer = inst.Env.HTTP()
			return impl, nil
		}})
	h := health.New(nil, nil, nil)
	return New(reg, &httpFor{}, h, slog.New(slog.NewTextHandler(io.Discard, nil))), h
}

var draft = config.Instance{Section: "downloadClients", Key: "draft", Type: "dl", Enabled: true, Settings: plugin.Settings{}}

func TestProbeTestsADraftWithTheGivenClientAndRecordsNoHealth(t *testing.T) {
	want := errors.New("wrong password")
	impl := &probed{test: func(context.Context) error { return want }}
	var doer plugin.HTTPDoer
	m, h := probeManager(impl, &doer)
	client := &http.Client{}
	if err := m.Probe(context.Background(), plugin.KindDownloader, draft, client); !errors.Is(err, want) {
		t.Fatal(err)
	}
	if doer != client || !impl.closed {
		t.Fatalf("doer %v closed %v", doer, impl.closed)
	}
	if len(h.List()) != 0 {
		t.Fatal("a draft test recorded health")
	}
	impl.test = func(context.Context) error { return nil }
	if err := m.Probe(context.Background(), plugin.KindDownloader, draft, client); err != nil {
		t.Fatal(err)
	}
}

func TestProbeReportsBuildFailuresPanicsAndTimeouts(t *testing.T) {
	var doer plugin.HTTPDoer
	m, _ := probeManager(panicky{}, &doer)
	if err := m.Probe(context.Background(), plugin.KindDownloader, draft, http.DefaultClient); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("panic: %v", err)
	}
	bad := draft
	bad.Settings = plugin.Settings{"fail": "x"}
	if err := m.Probe(context.Background(), plugin.KindDownloader, bad, http.DefaultClient); err == nil {
		t.Fatal("build failure passed")
	}
	slow := &probed{test: func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }}
	m, _ = probeManager(slow, &doer)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := m.Probe(ctx, plugin.KindDownloader, draft, http.DefaultClient); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	if ProbeTimeout != 30*time.Second {
		t.Fatal(ProbeTimeout)
	}
	m, _ = probeManager("no tester", &doer)
	if err := m.Probe(context.Background(), plugin.KindDownloader, draft, http.DefaultClient); err != nil {
		t.Fatal(err)
	}
	if err := m.Probe(context.Background(), plugin.KindNotifier, draft, http.DefaultClient); err == nil || !strings.Contains(err.Error(), "no notifier plugin") {
		t.Fatalf("a plugin of another kind was probed: %v", err)
	}
	gone := draft
	gone.Type = "gone"
	if err := m.Probe(context.Background(), plugin.KindDownloader, gone, http.DefaultClient); err == nil || !strings.Contains(err.Error(), "no downloader plugin gone") {
		t.Fatalf("a missing plugin was probed: %v", err)
	}
}
