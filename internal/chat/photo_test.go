// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/store"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// fakeImages serves pictures by address.
type fakeImages struct {
	data  map[string][]byte
	asked []string
}

func (f *fakeImages) Photo(_ context.Context, source string) ([]byte, error) {
	f.asked = append(f.asked, source)
	if b, ok := f.data[source]; ok {
		return b, nil
	}
	return nil, errors.New("cannot fetch")
}

func photoEntry(chat, edit int64, p *abi.ChatPhoto) store.ChatOutbox {
	m := say("Dune (2021)")
	m.Photo = p
	return store.ChatOutbox{Instance: "phone", ChatID: chat, EditID: edit, Message: m, NextAt: t0, ExpiresAt: t0.Add(time.Hour), CreatedAt: t0}
}

func TestDeliveryUploadsThePictureOrSendsText(t *testing.T) {
	ctx := context.Background()
	f := newRunner(t)
	img := &fakeImages{data: map[string][]byte{"https://img.example/p.jpg": []byte("jpeg")}}
	f.r.images = img
	_ = f.repo.Enqueue(ctx,
		photoEntry(1, 0, &abi.ChatPhoto{Source: "https://img.example/p.jpg"}),
		photoEntry(2, 0, &abi.ChatPhoto{Source: "https://img.example/gone.jpg"}),
		photoEntry(3, 7, &abi.ChatPhoto{Source: "https://img.example/p.jpg", Keep: true}),
		photoEntry(4, 0, &abi.ChatPhoto{Source: "https://img.example/p.jpg", Keep: true}),
		photoEntry(5, 0, &abi.ChatPhoto{}))
	f.r.flush(ctx)
	if len(f.bot.sent) != 5 {
		t.Fatalf("%d", len(f.bot.sent))
	}
	got := map[int64]*abi.ChatPhoto{}
	for _, s := range f.bot.sent {
		got[s.ChatID] = s.Message.Photo
	}
	if p := got[1]; p == nil || string(p.Data) != "jpeg" || p.Source != "" || p.Keep {
		t.Errorf("uploaded: %+v", p)
	}
	if got[2] != nil || got[5] != nil {
		t.Errorf("a picture that cannot be read is left out: %+v %+v", got[2], got[5])
	}
	if p := got[3]; p == nil || !p.Keep || p.Data != nil {
		t.Errorf("an edit keeping its picture uploads nothing: %+v", p)
	}
	if p := got[4]; p == nil || p.Keep || string(p.Data) != "jpeg" {
		t.Errorf("a new message cannot keep a picture: %+v", p)
	}
	if len(img.asked) != 3 {
		t.Errorf("asked %v", img.asked)
	}
	if pending, _ := f.repo.Pending(ctx, "phone"); len(pending) != 0 {
		t.Fatal("left over")
	}
}

func TestDeliveryWithoutAnImageSourceSendsText(t *testing.T) {
	ctx := context.Background()
	f := newRunner(t)
	_ = f.repo.Enqueue(ctx, photoEntry(1, 0, &abi.ChatPhoto{Source: "https://img.example/p.jpg"}))
	f.r.flush(ctx)
	if len(f.bot.sent) != 1 || f.bot.sent[0].Message.Photo != nil {
		t.Fatalf("%+v", f.bot.sent)
	}
}

func TestAnEmptyPictureIsLeftOutAndAnyOtherSent(t *testing.T) {
	ctx := context.Background()
	f := newRunner(t)
	f.r.images = &fakeImages{data: map[string][]byte{"https://img.example/empty.jpg": {}, "https://img.example/tiny.jpg": []byte("x")}}
	_ = f.repo.Enqueue(ctx, photoEntry(1, 0, &abi.ChatPhoto{Source: "https://img.example/empty.jpg"}),
		photoEntry(2, 0, &abi.ChatPhoto{Source: "https://img.example/tiny.jpg"}))
	f.r.flush(ctx)
	if len(f.bot.sent) != 2 || f.bot.sent[0].Message.Photo != nil || f.bot.sent[1].Message.Photo == nil {
		t.Fatalf("%+v", f.bot.sent)
	}
}
