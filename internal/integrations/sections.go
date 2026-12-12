// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package integrations manages download clients, notifiers, media servers
// and metadata providers added in the web UI next to those from the config
// file: adding, editing, testing, enabling and removing them. The config file
// always wins on a shared key; a stored copy it hides is kept and returns
// when the config entry goes away.
package integrations

import (
	"slices"

	"github.com/jrand0m/lootarr/internal/plugin"
)

// Section is one config section of integrations and the plugin kind it holds.
type Section struct {
	ID       string
	Kind     plugin.Kind
	Editable bool // entries can be added and changed in the web UI
}

// Sections are the integration sections, in screen order; chat bots are
// listed read-only.
var Sections = []Section{
	{ID: plugin.KindDownloader.Section(), Kind: plugin.KindDownloader, Editable: true},
	{ID: plugin.KindNotifier.Section(), Kind: plugin.KindNotifier, Editable: true},
	{ID: plugin.KindMediaServer.Section(), Kind: plugin.KindMediaServer, Editable: true},
	{ID: plugin.KindMetadata.Section(), Kind: plugin.KindMetadata, Editable: true},
	{ID: plugin.KindChatbot.Section(), Kind: plugin.KindChatbot},
}

// SectionOf finds a section by id.
func SectionOf(id string) (Section, bool) {
	i := slices.IndexFunc(Sections, func(s Section) bool { return s.ID == id })
	if i < 0 {
		return Section{}, false
	}
	return Sections[i], true
}
