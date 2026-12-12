// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package lifecycle_test

import (
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/lifecycle"
)

var now = time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

const limit = 48 * time.Hour

func at(d time.Duration) *time.Time {
	t := now.Add(-d)
	return &t
}

func dl(id int64, st domain.DownloadState) lifecycle.DownloadView {
	return lifecycle.DownloadView{ID: id, State: st, KindActive: true, GrabbedAt: now.Add(-100 * time.Hour)}
}

// done is an imported, stopped torrent whose files are in the library: the
// steady rule removes it.
func done() lifecycle.Torrent {
	return lifecycle.Torrent{
		Record: lifecycle.Record{
			ID: 1, Client: "qbt", InfoHash: hexHash, Name: "Show.S01", Category: "tv",
			SavePath: "/downloads", Size: 100, Phase: lifecycle.PhaseStopped, CompletedOn: at(72 * time.Hour),
		},
		Downloads: []lifecycle.DownloadView{dl(10, domain.StateImported)},
		Verdict:   lifecycle.VerdictInLibrary,
		Files:     []fv{media("Show.S01/e1.mkv", copied)},
	}
}

func settings() lifecycle.ClientSettings {
	return lifecycle.ClientSettings{Supported: true, AutoRemove: true, KeepSeeding: []string{"lan", "lootarr-share"}, SeedQueueLimit: limit}
}

func leave(reason string) lifecycle.Decision {
	return lifecycle.Decision{Action: lifecycle.ActLeave, Reason: reason}
}

const (
	reasonStopped  = "imported and stopped"
	reasonQueue    = "imported, waited in the seeding queue longer than the seeding limit"
	reasonGivenUp  = "lootarr gave up on this download"
	reasonOnlyCopy = "only copy: the library does not hold these files"
	reasonUnknown  = "files missing or not visible"
)

func TestDecide(t *testing.T) {
	removeStopped := lifecycle.Decision{Action: lifecycle.ActRemoveImported, Cause: lifecycle.CauseImportedStopped, Reason: reasonStopped}
	removeQueued := lifecycle.Decision{Action: lifecycle.ActRemoveImported, Cause: lifecycle.CauseSeedQueueExpired, Reason: reasonQueue}
	removeGivenUp := lifecycle.Decision{Action: lifecycle.ActRemoveGivenUp, Cause: lifecycle.CauseGivenUp, Reason: reasonGivenUp}
	check := func(d lifecycle.Decision) lifecycle.Decision { d.Action = lifecycle.ActCheck; return d }
	queued := func(completed *time.Time) func(*lifecycle.Torrent, *lifecycle.ClientSettings) {
		return func(t *lifecycle.Torrent, _ *lifecycle.ClientSettings) {
			t.Phase = lifecycle.PhaseSeedQueued
			t.CompletedOn = completed
		}
	}
	failed := func(t *lifecycle.Torrent, _ *lifecycle.ClientSettings) {
		t.Downloads = []lifecycle.DownloadView{dl(10, domain.StateFailed), dl(11, domain.StateFailed)}
		t.Phase = lifecycle.PhaseStalled
		t.Verdict = lifecycle.VerdictOnlyCopy
	}
	for _, tc := range []struct {
		name   string
		change func(*lifecycle.Torrent, *lifecycle.ClientSettings)
		want   lifecycle.Decision
	}{
		{"imported, stopped, in library", func(*lifecycle.Torrent, *lifecycle.ClientSettings) {}, removeStopped},
		{"client not supported", func(_ *lifecycle.Torrent, s *lifecycle.ClientSettings) { s.Supported = false }, leave("the client cannot report torrents")},
		{"not supported wins over auto removal off", func(_ *lifecycle.Torrent, s *lifecycle.ClientSettings) { s.Supported, s.AutoRemove = false, false }, leave("the client cannot report torrents")},
		{"automatic removal off", func(_ *lifecycle.Torrent, s *lifecycle.ClientSettings) { s.AutoRemove = false }, leave("automatic removal is off")},
		{"auto removal off wins over keep seeding", func(t *lifecycle.Torrent, s *lifecycle.ClientSettings) { s.AutoRemove = false; t.Category = "lan" }, leave("automatic removal is off")},
		{"category kept seeding", func(t *lifecycle.Torrent, _ *lifecycle.ClientSettings) { t.Category = "lootarr-share" }, leave("kept seeding")},
		{"keep seeding wins over not grabbed", func(t *lifecycle.Torrent, _ *lifecycle.ClientSettings) { t.Category = "lan"; t.Downloads = nil }, leave("kept seeding")},
		{"not grabbed", func(t *lifecycle.Torrent, _ *lifecycle.ClientSettings) { t.Downloads = nil }, leave("not grabbed by lootarr")},
		{"one download held", func(t *lifecycle.Torrent, _ *lifecycle.ClientSettings) {
			h := dl(11, domain.StateImported)
			h.Held = true
			t.Downloads = append(t.Downloads, h)
		}, leave("on hold")},
		{"held wins over inactive kind", func(t *lifecycle.Torrent, _ *lifecycle.ClientSettings) {
			t.Downloads[0].Held = true
			t.Downloads[0].KindActive = false
		}, leave("on hold")},
		{"media kind not active", func(t *lifecycle.Torrent, _ *lifecycle.ClientSettings) {
			t.Downloads = append(t.Downloads, dl(11, domain.StateImported))
			t.Downloads[1].KindActive = false
		}, leave("media kind not active")},
		{"inactive kind wins over removed", func(t *lifecycle.Torrent, _ *lifecycle.ClientSettings) {
			t.Downloads[0].KindActive = false
			t.Downloads[0].State = domain.StateRemoved
		}, leave("media kind not active")},
		{"a download removed by lootarr", func(t *lifecycle.Torrent, _ *lifecycle.ClientSettings) {
			t.Downloads = append(t.Downloads, dl(11, domain.StateRemoved))
		}, leave("removed by lootarr; only the cleanup removes it")},
		{"removed wins over given up", func(t *lifecycle.Torrent, _ *lifecycle.ClientSettings) {
			t.Downloads = []lifecycle.DownloadView{dl(10, domain.StateFailed), dl(11, domain.StateRemoved)}
		}, leave("removed by lootarr; only the cleanup removes it")},
		{"given up", failed, removeGivenUp},
		{"given up with unknown files", func(t *lifecycle.Torrent, s *lifecycle.ClientSettings) {
			failed(t, s)
			t.Verdict = lifecycle.VerdictUnknown
		}, removeGivenUp},
		{"given up in library", func(t *lifecycle.Torrent, s *lifecycle.ClientSettings) {
			failed(t, s)
			t.Verdict = lifecycle.VerdictInLibrary
		}, removeGivenUp},
		{"given up without a verdict", func(t *lifecycle.Torrent, s *lifecycle.ClientSettings) {
			failed(t, s)
			t.Verdict = lifecycle.VerdictNone
		}, check(removeGivenUp)},
		{"given up while checking", func(t *lifecycle.Torrent, s *lifecycle.ClientSettings) {
			failed(t, s)
			t.Verdict = lifecycle.VerdictChecking
		}, check(removeGivenUp)},
		{"one failed, one imported", func(t *lifecycle.Torrent, _ *lifecycle.ClientSettings) {
			t.Downloads = append(t.Downloads, dl(11, domain.StateFailed))
		}, leave("not imported yet")},
		{"one imported, one importing", func(t *lifecycle.Torrent, _ *lifecycle.ClientSettings) {
			t.Downloads = append(t.Downloads, dl(11, domain.StateImporting))
		}, leave("not imported yet")},
		{"import blocked", func(t *lifecycle.Torrent, _ *lifecycle.ClientSettings) {
			t.Downloads = []lifecycle.DownloadView{dl(10, domain.StateImporting), dl(11, domain.StateImportBlocked)}
		}, leave("not fully imported")},
		{"still seeding", func(t *lifecycle.Torrent, _ *lifecycle.ClientSettings) { t.Phase = lifecycle.PhaseSeeding }, leave("still seeding")},
		{"seed queued exactly the limit", queued(at(limit)), removeQueued},
		{"seed queued past the limit", queued(at(limit + time.Hour)), removeQueued},
		{"seed queued one ns before the limit", queued(at(limit - time.Nanosecond)), leave("waiting for a seeding slot")},
		{"seed queued with a one-nanosecond limit", func(t *lifecycle.Torrent, s *lifecycle.ClientSettings) {
			queued(at(time.Nanosecond))(t, s)
			s.SeedQueueLimit = time.Nanosecond
		}, removeQueued},
		{"seed queued without a completion time", queued(nil), leave("waiting for a seeding slot")},
		{"seed queued with the limit off", func(t *lifecycle.Torrent, s *lifecycle.ClientSettings) {
			queued(at(1000*time.Hour))(t, s)
			s.SeedQueueLimit = 0
		}, leave("waiting for a seeding slot")},
		{"seed queued past the limit, no verdict yet", func(t *lifecycle.Torrent, s *lifecycle.ClientSettings) {
			queued(at(limit))(t, s)
			t.Verdict = lifecycle.VerdictNone
		}, check(removeQueued)},
		{"stopped ignores the queue limit", func(t *lifecycle.Torrent, s *lifecycle.ClientSettings) {
			t.CompletedOn = nil
			s.SeedQueueLimit = 0
		}, removeStopped},
		{"downloading", func(t *lifecycle.Torrent, _ *lifecycle.ClientSettings) { t.Phase = lifecycle.PhaseDownloading }, leave("not finished in the client")},
		{"missing files in the client", func(t *lifecycle.Torrent, _ *lifecycle.ClientSettings) { t.Phase = lifecycle.PhaseMissingFiles }, leave("not finished in the client")},
		{"stopped, no verdict yet", func(t *lifecycle.Torrent, _ *lifecycle.ClientSettings) { t.Verdict = lifecycle.VerdictNone }, check(removeStopped)},
		{"stopped, checking", func(t *lifecycle.Torrent, _ *lifecycle.ClientSettings) { t.Verdict = lifecycle.VerdictChecking }, check(removeStopped)},
		{"stopped, only copy", func(t *lifecycle.Torrent, _ *lifecycle.ClientSettings) { t.Verdict = lifecycle.VerdictOnlyCopy }, leave(reasonOnlyCopy)},
		{"stopped, unknown", func(t *lifecycle.Torrent, _ *lifecycle.ClientSettings) { t.Verdict = lifecycle.VerdictUnknown }, leave(reasonUnknown)},
		{"two imported downloads of one hash", func(t *lifecycle.Torrent, _ *lifecycle.ClientSettings) {
			t.Downloads = append(t.Downloads, dl(11, domain.StateImported))
		}, removeStopped},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tor, s := done(), settings()
			tc.change(&tor, &s)
			if got := lifecycle.Decide(tor, s, now); got != tc.want {
				t.Fatalf("Decide = %#v, want %#v", got, tc.want)
			}
		})
	}
}
