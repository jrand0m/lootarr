package movies

import (
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
)

func TestAMovieMadeUnavailableIsAnnouncedAgainWhenItAirs(t *testing.T) {
	e := newEnv(t)
	m, _, err := e.svc.Add(ctx, AddRequest{TMDBID: 700, MinAvailability: "announced"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.CheckAvailability(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(e.rec.Of(domain.EvItemAvailable)); n != 0 {
		t.Fatalf("a movie already available when added is not announced: %d", n)
	}
	later := "inCinemas"
	if _, err := e.svc.Update(ctx, m.ID, Patch{MinAvailability: &later}); err != nil {
		t.Fatal(err)
	}
	e.now = time.Date(2024, 6, 10, 0, 0, 1, 0, time.UTC)
	if _, err := e.svc.CheckAvailability(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(e.rec.Of(domain.EvItemAvailable)); n != 1 {
		t.Fatalf("a movie pushed back and then aired is announced again: %d announcements", n)
	}
}

func TestEditingAnAvailableMovieDoesNotAnnounceItAgain(t *testing.T) {
	e := newEnv(t)
	m, _, err := e.svc.Add(ctx, AddRequest{TMDBID: 700, MinAvailability: "announced"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.CheckAvailability(ctx); err != nil {
		t.Fatal(err)
	}
	profile := "any"
	if _, err := e.svc.Update(ctx, m.ID, Patch{ProfileKey: &profile}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.CheckAvailability(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(e.rec.Of(domain.EvItemAvailable)); n != 0 {
		t.Fatalf("%d announcements", n)
	}
}

func TestAFieldErrorNamesTheFieldAndTheProblem(t *testing.T) {
	if got := (FieldError{"rootFolder", "is wrong"}).Error(); got != "rootFolder: is wrong" {
		t.Fatalf("%q", got)
	}
}
