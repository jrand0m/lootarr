// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package queue

import (
	"fmt"
	"strings"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/store"
)

// Why a download needs the owner before lootarr processes it.
const (
	ReasonKindOff         = "kind-off"         // its media kind is in shadow mode or turned off
	ReasonUnlinked        = "unlinked"         // no library item to import it into
	ReasonForeignCategory = "foreign-category" // filed under a category lootarr does not use for its kind
	ReasonImportBlocked   = "import-blocked"   // the import held it back
)

// Attention explains why lootarr will not process a download on its own and
// whether assigning it to a kind and library items can help.
type Attention struct {
	Reason     string `json:"reason"`
	Message    string `json:"message"`
	Assignable bool   `json:"assignable"`
}

// Row is a queue entry with its attention, when it needs any.
type Row struct {
	store.StoredDownload
	Attention *Attention `json:"attention,omitempty"`
}

// quiet are the states nobody needs to act on: the import owns the
// download, or it is done.
var quiet = map[domain.DownloadState]bool{domain.StateImporting: true, domain.StateImported: true, domain.StateRemoved: true}

// Triage says why a download will not be processed without the owner (nil
// when it will, or when it is held, importing or done). own is the category
// the download's client uses for its kind ("" when unknown); mode is its
// kind's mode. The first reason that applies wins.
func Triage(d store.StoredDownload, own string, mode domain.KindMode) *Attention {
	if quiet[d.State] || d.OnHold() {
		return nil
	}
	if a := kindOff(d.Kind, mode); a != nil {
		return a
	}
	switch {
	case len(d.Links) == 0:
		return &Attention{Reason: ReasonUnlinked, Message: "Not linked to a library item: lootarr cannot import it", Assignable: true}
	case own != "" && d.Category != own:
		return &Attention{Reason: ReasonForeignCategory, Assignable: true,
			Message: fmt.Sprintf("In the client's “%s” category; lootarr files %s under “%s”", d.Category, lowerName(d.Kind), own)}
	case d.State == domain.StateImportBlocked:
		return &Attention{Reason: ReasonImportBlocked, Message: blockedMessage(d.StatusReason), Assignable: true}
	}
	return nil
}

// offModes say what lootarr does with a download of a kind that is not active.
var offModes = map[domain.KindMode]string{
	domain.ModeShadow:   "in shadow mode: lootarr watches this download and imports nothing",
	domain.ModeDisabled: "turned off: lootarr leaves this download alone",
}

// kindOff is the attention of a download whose kind is not active; nil
// when it is, or when the kind is unknown.
func kindOff(kind domain.MediaKind, mode domain.KindMode) *Attention {
	words, off := offModes[mode]
	if kind == "" || !off {
		return nil
	}
	return &Attention{Reason: ReasonKindOff, Message: kindName(kind) + " " + are(kind) + " " + words}
}

func blockedMessage(reason string) string {
	if reason == "" {
		return "Import blocked"
	}
	return "Import blocked: " + reason
}

var kindNames = map[domain.MediaKind]string{domain.KindMovie: "Movies", domain.KindTV: "TV", domain.KindMusic: "Music", domain.KindBook: "Books"}

// kindName is a kind's name for messages: "Movies", "TV".
func kindName(k domain.MediaKind) string {
	if n, ok := kindNames[k]; ok {
		return n
	}
	return "This kind"
}

// lowerName is kindName inside a sentence ("movies", but "TV").
func lowerName(k domain.MediaKind) string {
	if k == domain.KindTV {
		return "TV"
	}
	return strings.ToLower(kindName(k))
}

// are agrees with the kind's name: "Movies are", "TV is".
func are(k domain.MediaKind) string {
	if k == domain.KindMovie || k == domain.KindBook {
		return "are"
	}
	return "is"
}

// Rows adds to each download the attention it needs, if any (nil for none).
func (s *Service) Rows(list []store.StoredDownload) []Row {
	if list == nil {
		return nil
	}
	out := make([]Row, len(list))
	for i, d := range list {
		out[i] = Row{StoredDownload: d, Attention: Triage(d, s.ownCategory(d), s.d.Modes.Of(d.Kind))}
	}
	return out
}

// ownCategory is the category the download's client files its kind under;
// "" when the kind or the client is unknown.
func (s *Service) ownCategory(d store.StoredDownload) string {
	dl, ok := s.downloader(d.Downloader)
	if !ok || d.Kind == "" {
		return ""
	}
	return CategoryFor(dl, d.Kind)
}
