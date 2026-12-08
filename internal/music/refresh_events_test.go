// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package music

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

func TestRefreshWithNothingNewPublishesNoUpdate(t *testing.T) {
	f := newFixture(t)
	ar := f.add(t)
	res, err := f.svc.Refresh(context.Background(), ar.ID)
	f.svc.Stop()
	if err != nil || res.Added != 0 || len(f.pub.of(domain.EvItemUpdated)) != 0 {
		t.Fatalf("%+v %v %d", res, err, len(f.pub.of(domain.EvItemUpdated)))
	}
}

func TestTheRefreshJobReportsAnArtistThatFailsAfterTheCadence(t *testing.T) {
	f := newFixture(t)
	f.add(t)
	later := now.Add(RefreshCadence + time.Hour)
	f.svc.d.Now = func() time.Time { return later }
	if err := f.svc.RefreshAll(context.Background()); err != nil {
		t.Fatalf("a healthy refresh failed: %v", err)
	}
	f.svc.Stop()
	later = later.Add(RefreshCadence + time.Hour)
	f.meta.err = errors.New("provider down")
	if err := f.svc.RefreshAll(context.Background()); err == nil {
		t.Fatal("the failed refresh was swallowed")
	}
}

func TestAnAlbumReleasedIsAnnouncedAsMonitored(t *testing.T) {
	f := newFixture(t)
	ar := f.add(t)
	f.meta.mu.Lock()
	f.meta.rec.Albums = append(f.meta.rec.Albums, plugin.AlbumRecord{MBID: "g4", Title: "Fresh", PrimaryType: "Album", FirstRelease: date(2026, 5)})
	f.meta.mu.Unlock()
	if _, err := f.svc.Refresh(context.Background(), ar.ID); err != nil {
		t.Fatal(err)
	}
	f.svc.Stop()
	must(t, f.svc.CheckReleased(context.Background()))
	av := f.pub.of(domain.EvItemAvailable)
	if len(av) != 1 || !av[0].Data.(domain.ItemEventData).Monitored {
		t.Fatalf("%+v", av)
	}
}

// failingPending lists one due album and then fails.
type failingPending struct{ Repo }

func (r failingPending) PendingAvailability(ctx context.Context, fn func(domain.Album) error) error {
	if err := r.Repo.PendingAvailability(ctx, fn); err != nil {
		return err
	}
	return errors.New("listing broke")
}

func TestAFailingAvailabilityListAnnouncesNothing(t *testing.T) {
	f := newFixture(t)
	ar := f.add(t)
	f.meta.mu.Lock()
	f.meta.rec.Albums = append(f.meta.rec.Albums, plugin.AlbumRecord{MBID: "g4", Title: "Fresh", PrimaryType: "Album", FirstRelease: date(2026, 5)})
	f.meta.mu.Unlock()
	if _, err := f.svc.Refresh(context.Background(), ar.ID); err != nil {
		t.Fatal(err)
	}
	f.svc.Stop()
	f.svc.d.Repo = failingPending{f.svc.d.Repo}
	if err := f.svc.CheckReleased(context.Background()); err == nil {
		t.Fatal("the failure was swallowed")
	}
	if n := len(f.pub.of(domain.EvItemAvailable)); n != 0 {
		t.Fatalf("%d announcements after a failed listing", n)
	}
}

func TestMonitoringWhatIsAlreadyMonitoredPublishesNothing(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	ar := f.add(t)
	albums, _ := f.svc.Albums(ctx, ar.ID)
	first := albums[0] // monitored by the profile, not pinned by hand
	if n, err := f.svc.SetAlbumsMonitored(ctx, []int64{first.ID}, true); err != nil || n != 1 {
		t.Fatalf("pinning it by hand changes the pin: %d %v", n, err)
	}
	f.svc.Stop()
	before := len(f.pub.of(domain.EvItemUpdated))
	if n, err := f.svc.SetAlbumsMonitored(ctx, []int64{first.ID}, true); err != nil || n != 0 {
		t.Fatalf("%d %v", n, err)
	}
	if got := len(f.pub.of(domain.EvItemUpdated)); got != before {
		t.Fatalf("a change that changed nothing published %d events", got-before)
	}
}

func TestAMissingRootFolderIsReportedWithItsPath(t *testing.T) {
	f := newFixture(t)
	gone := f.root + "/gone"
	f.svc.d.RootFolders = func() []string { return []string{gone} }
	_, _, err := f.svc.Add(context.Background(), AddRequest{MBID: "a1", ProfileKey: "lossless"})
	want := "rootFolder: " + gone + " is not an accessible directory"
	if err == nil || err.Error() != want {
		t.Fatalf("%v", err)
	}
}
