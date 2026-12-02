package musicauto

import (
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
)

func TestOnlyResearchingFailuresSearchAgain(t *testing.T) {
	f := newFixture(t)
	ar, _ := f.mus.Artist(ctx, f.artID)
	albums, _ := f.mus.Albums(ctx, f.artID)
	item := albums[0].EventItem(ar.Name)
	f.svc.OnFailure(ctx, domain.Event{Type: domain.EvItemUpdated, Items: []domain.EventItem{item}})
	if f.searches() != 0 {
		t.Fatalf("an event that is no failure searched: %d", f.searches())
	}
	f.svc.OnFailure(ctx, domain.Event{Type: domain.EvDownloadFailed, Items: []domain.EventItem{item},
		Data: domain.DownloadEventData{Reason: "stalled"}})
	if f.searches() != 1 {
		t.Fatalf("a failed download searches again: %d", f.searches())
	}
}
