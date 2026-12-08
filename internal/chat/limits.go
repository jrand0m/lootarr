// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package chat

import "unicode/utf16"

// limits are the chat platform's limits the messages are designed against.
type limits struct {
	Text       int `json:"text"`       // characters of a message's text
	Caption    int `json:"caption"`    // characters of a picture's caption
	RowButtons int `json:"rowButtons"` // buttons in one row
	Buttons    int `json:"buttons"`    // buttons in one message
	DataBytes  int `json:"dataBytes"`  // bytes of one button's data
}

// platform are Telegram's limits.
var platform = limits{Text: 4096, Caption: 1024, RowButtons: 8, Buttons: 100, DataBytes: 64}

// utf16Len is a text's length in UTF-16 units, as the platform counts it:
// a character outside the basic plane, such as most emoji, counts two.
func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}
