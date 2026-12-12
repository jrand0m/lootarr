// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"testing"

	"github.com/jrand0m/lootarr/internal/chat/marks"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

func TestChatBotsSkipFilesAdoptedInPlace(t *testing.T) {
	ref := domain.ItemRef{Kind: domain.KindMovie, ID: 1}
	ev := func(placement string) domain.Event {
		return domain.Event{Type: domain.EvImportCompleted, Items: []domain.EventItem{{Ref: ref, Title: "Example Movie"}},
			Data: domain.ImportEventData{Outcome: domain.ImportOutcome{Status: domain.ImportImported, Items: []domain.ImportItem{
				{Item: ref, Outcome: "imported", NewPaths: []string{"/m/Example Movie (2021)/Example Movie (2021).mkv"}, Placement: placement}}}}}
	}
	all := []string{abi.NotifyGrab, abi.NotifyImport, abi.NotifyDownloadFailed, abi.NotifyHealth}
	if _, _, ok := notification(ev(domain.PlacementInPlace), all, marks.Emoji); ok {
		t.Fatal("an adoption in place sends no chat message")
	}
	if _, _, ok := notification(ev(""), all, marks.Emoji); !ok {
		t.Fatal("a download import sends its chat message")
	}
}
