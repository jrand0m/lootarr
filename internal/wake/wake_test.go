package wake

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestPokesCollapseAndNeverBlock(t *testing.T) {
	s := New()
	s.Poke()
	s.Poke() // would block on a full channel without the default
	select {
	case <-s:
	default:
		t.Fatal("no wake-up pending")
	}
	select {
	case <-s:
		t.Fatal("two wake-ups were kept")
	default:
	}
}

func TestSleepEndsWithItsContext(t *testing.T) {
	if err := Sleep(context.Background(), time.Millisecond); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	if err := Sleep(ctx, time.Hour); !errors.Is(err, context.Canceled) || time.Since(start) > time.Second {
		t.Fatal(err)
	}
}
