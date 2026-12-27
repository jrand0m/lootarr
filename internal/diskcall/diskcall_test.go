// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package diskcall

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestAnAnswerComesBack(t *testing.T) {
	c := New(time.Second)
	if n, err := Ask(context.Background(), c, "/a", func() int { return 7 }); n != 7 || err != nil {
		t.Fatal(n, err)
	}
	if n, err := Ask(context.Background(), c, "/a", func() int { return 8 }); n != 8 || err != nil {
		t.Fatal("the next call runs again", n, err)
	}
}

// A hard network mount never answers: every ask must come back in time and
// only one call may stay behind.
func TestAFolderThatNeverAnswersHoldsOneCall(t *testing.T) {
	c := New(20 * time.Millisecond)
	release := make(chan struct{})
	var calls atomic.Int32
	hang := func() int { calls.Add(1); <-release; return 1 }
	for range 100 {
		if n, err := Ask(context.Background(), c, "/dead", hang); n != 0 || !errors.Is(err, ErrNoAnswer) {
			t.Fatal(n, err)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("%d calls hang, want 1", calls.Load())
	}
	start := time.Now()
	_, _ = Ask(context.Background(), c, "/dead", hang)
	if d := time.Since(start); d > 15*time.Millisecond {
		t.Fatalf("an overdue folder is not waited for again: %v", d)
	}
	if n, err := Ask(context.Background(), c, "/fine", func() int { return 2 }); n != 2 || err != nil {
		t.Fatal("another folder still answers", n, err)
	}
	close(release)
	for deadline := time.Now().Add(2 * time.Second); ; time.Sleep(time.Millisecond) {
		if n, err := Ask(context.Background(), c, "/dead", func() int { return 3 }); err == nil && n == 3 {
			return
		} else if time.Now().After(deadline) {
			t.Fatal("the folder is asked again once it answers", n, err)
		}
	}
}

func TestAskersOfOnePathTakeTurns(t *testing.T) {
	c := New(2 * time.Second)
	started, release := make(chan struct{}), make(chan struct{})
	go func() { _, _ = Ask(context.Background(), c, "/a", func() int { close(started); <-release; return 1 }) }()
	<-started
	got := make(chan int)
	go func() { n, _ := Ask(context.Background(), c, "/a", func() int { return 2 }); got <- n }()
	select {
	case <-got:
		t.Fatal("the second call ran beside the first")
	case <-time.After(20 * time.Millisecond):
	}
	close(release)
	if n := <-got; n != 2 {
		t.Fatal(n)
	}
}

func TestACancelledAskEnds(t *testing.T) {
	c := New(time.Minute)
	release := make(chan struct{})
	defer close(release)
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(10*time.Millisecond, cancel)
	if _, err := Ask(ctx, c, "/a", func() int { <-release; return 1 }); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestDirAndExists(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "f")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	gone := filepath.Join(dir, "gone")
	for _, tc := range []struct {
		path        string
		dir, exists bool
	}{{dir, true, true}, {file, false, true}, {gone, false, false}} {
		if d := Dir(tc.path); (d == nil) != tc.dir {
			t.Errorf("Dir(%s) = %v", tc.path, d)
		}
		if e := Exists(tc.path); e != tc.exists {
			t.Errorf("Exists(%s) = %v", tc.path, e)
		}
	}
}

func TestDirAndExistsOfAFolderThatNeverAnswers(t *testing.T) {
	old := Shared
	defer func() { Shared = old }()
	Shared = New(5 * time.Millisecond)
	release := make(chan struct{})
	defer close(release)
	_, _ = Ask(context.Background(), Shared, "/dead", func() int { <-release; return 1 })
	if err := Dir("/dead"); !errors.Is(err, ErrNoAnswer) {
		t.Error(err)
	}
	if Exists("/dead") {
		t.Error("no answer is not a yes")
	}
}
