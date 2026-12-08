// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/jrand0m/lootarr/internal/federation/peerdl"
)

func pacedRead(ctx context.Context, r io.ReadSeeker) (int, error) {
	p := paced{ReadSeeker: r, ctx: ctx, bucket: peerdl.NewBucket(1<<20, peerdl.SystemClock{})}
	return p.Read(make([]byte, 8))
}

type seekless struct{ io.Reader }

func (seekless) Seek(int64, int) (int64, error) { return 0, nil }

func TestPacedReadKeepsTheEndOfTheFile(t *testing.T) {
	n, err := pacedRead(context.Background(), seekless{iotest.DataErrReader(strings.NewReader("x"))})
	if n != 1 || err != io.EOF {
		t.Fatalf("read %d %v, want the last byte with the end", n, err)
	}
}

func TestPacedReadStopsWhenTheUploadIsCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if n, err := pacedRead(ctx, strings.NewReader("x")); n != 1 || !errors.Is(err, context.Canceled) {
		t.Fatalf("read %d %v, want the byte and the cancel", n, err)
	}
	if n, err := pacedRead(ctx, strings.NewReader("")); n != 0 || err != io.EOF {
		t.Fatalf("read %d %v at the end, want the end", n, err)
	}
}
