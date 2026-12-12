// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import (
	"context"
	"slices"
	"strconv"

	"github.com/jrand0m/lootarr/internal/chat/marks"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// rootFolderType is the health type of a root folder.
const rootFolderType = "rootFolder"

// The fix buttons of the health message: four a row, two rows at most.
const (
	fixesPerRow = 4
	maxFixes    = 8
)

// fixTools re-check a problem of each type: safe to repeat, changing no
// setting. A rate-limited indexer has no fix while its wait runs (it is
// not a problem then), and other integrations have none.
var fixTools = map[string]string{"downloader": "test_downloader", "indexer": "test_indexer", rootFolderType: "check_root_folders"}

// fixArgs name the argument that carries the key, per type.
var fixArgs = map[string]string{"downloader": "downloader", "indexer": "indexer"}

// fixRef is what a fix button checks again: a health ref, or a root folder
// by its path; why is what the message showed, kept as the reason.
type fixRef struct {
	Type string `json:"ty"`
	Key  string `json:"ky"`
	Why  string `json:"wy,omitempty"`
}

func (r fixRef) name() string {
	if r.Type == rootFolderType {
		return r.Key
	}
	return r.Type + " " + r.Key
}

// fixable reports an integration with a safe fix. A download client's
// setup warning is fixed in the client; a passing test would only hide it
// until lootarr checks the setting again.
func fixable(i integration) bool {
	return fixTools[i.Ref.Type] != "" && !(i.Ref.Type == "downloader" && i.Class == "setup")
}

// fixButtons add a button per fixable problem, labelled with its number.
func (v *view) fixButtons(fixes []numbered) {
	var buttons []abi.ChatButton
	for _, f := range fixes[:min(len(fixes), maxFixes)] {
		buttons = append(buttons, v.button(marks.Of(v.c.family, marks.ActionRefresh)+" "+strconv.Itoa(f.n), action{Kind: actFix, Fix: &f.ref}))
	}
	for row := range slices.Chunk(buttons, fixesPerRow) {
		v.row(row...)
	}
}

// fixDone is how a dispatched fix went: the problem and the tool's error.
type fixDone struct {
	ref fixRef
	err error
}

// fix dispatches a fix button's check with its reason, then shows how it
// went above the health message read again.
func (c *conv) fix(ctx context.Context, u abi.ChatUpdate, a action) (abi.ChatMessage, error) {
	r := *a.Fix
	args := map[string]any{"reason": "Health message: " + r.name() + ": " + r.Why}
	if name := fixArgs[r.Type]; name != "" {
		args[name] = r.Key
	}
	err := c.call(ctx, fixTools[r.Type], args, &struct{}{})
	return c.healthReport(ctx, u, &fixDone{ref: r, err: err})
}

// result is the line opening the health message after a fix: fixed when
// the problem is gone, else still failing with why. A tool error always
// says what went wrong.
func (d fixDone) result(look []problem, f marks.Family) []abi.ChatSpan {
	i := slices.IndexFunc(look, func(p problem) bool { return p.ref.Type == d.ref.Type && p.ref.Key == d.ref.Key })
	switch {
	case d.err != nil && i >= 0:
		return d.line(f, marks.StatusFailed, "still failing · "+toolError(d.err))
	case d.err != nil:
		return d.line(f, marks.StatusFailed, toolError(d.err))
	case i >= 0:
		return d.line(f, marks.StatusFailed, "still failing · "+look[i].ref.Why)
	}
	return d.line(f, marks.OutcomeDone, "fixed")
}

// unread is the result line when health could not be read again.
func (d fixDone) unread(f marks.Family) []abi.ChatSpan {
	if d.err != nil {
		return d.line(f, marks.StatusFailed, toolError(d.err))
	}
	return d.line(f, marks.OutcomeDone, "checked")
}

func (d fixDone) line(f marks.Family, mark, text string) []abi.ChatSpan {
	return line(plain(marks.Of(f, mark)+" "), bold(d.ref.name()), plain(": "+text))
}
