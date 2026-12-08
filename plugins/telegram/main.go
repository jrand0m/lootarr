// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Command telegram is the Telegram chat-bot module: lootarr answers its
// paired users on Telegram (status, pairing and more) through the Bot API,
// by long polling, so no inbound port is needed. Build it with
//
//	just build plugins telegram
//
// and check it with `lootarr plugin test <file.wasm>`.
package main

import (
	"github.com/jrand0m/lootarr/sdk/go/abi"
	"github.com/jrand0m/lootarr/sdk/go/plugin"
	"github.com/jrand0m/lootarr/sdk/go/plugin/chatbot"
)

// Setting keys.
const (
	keyToken             = "token"
	keyAPIURL            = "apiUrl"
	keyAllowedUsers      = "allowedUsers"
	keyPollSeconds       = "pollSeconds"
	keyCommandsPerMinute = "commandsPerMinute"
	keyNotifyGrab        = "notifyGrab"
	keyNotifyImport      = "notifyImport"
	keyNotifyFailed      = "notifyFailed"
	keyNotifyHealth      = "notifyHealth"
	keyMarks             = "marks"
)

// notifyKeys map the notification toggles onto lootarr's groups, in order.
var notifyKeys = []struct{ key, group string }{
	{keyNotifyGrab, abi.NotifyGrab}, {keyNotifyImport, abi.NotifyImport},
	{keyNotifyFailed, abi.NotifyDownloadFailed}, {keyNotifyHealth, abi.NotifyHealth},
}

// defaultAPI is Telegram's Bot API; a self-hosted Bot API server can replace it.
const defaultAPI = "https://api.telegram.org"

// manifest is plugin.json.
var manifest = plugin.Manifest{
	ID: "telegram", Name: "Telegram", Version: "0.4.0", Kind: abi.KindChatbot, ABIVersion: abi.Version,
	Description: "Talk to lootarr from Telegram: search and add movies, series and music, remove items, see the download clients and health, and get notified.",
	Author:      "lootarr", License: "PolyForm-Strict-1.0.0", Homepage: "https://github.com/jrand0m/lootarr",
	Permissions: abi.Permissions{HTTP: abi.HTTPPermission{Hosts: []string{"api.telegram.org", "$setting:" + keyAPIURL}},
		Secrets: []string{keyToken}},
	Settings: settingsSchema(),
}

func settingsSchema() abi.Schema {
	s := plugin.Schema(
		plugin.SecretField(keyToken, "Bot token").Required().
			Describe("The token BotFather gave you. Set it as an environment reference, never as plain text in a file."),
		plugin.String(keyAPIURL, "Bot API address").Pattern(abi.PatternURLHTTP).Default(defaultAPI).
			Describe("Leave as is unless you run your own Bot API server."),
		plugin.IntList(keyAllowedUsers, "Allowed Telegram user ids").MaxItems(20).
			Describe("These accounts may use the bot without pairing. Others pair with a one-time code."),
		plugin.Int(keyPollSeconds, "Wait for messages (seconds)").Range(1, 25).Default(25).
			Describe("How long one request waits for new messages; longer means fewer requests."),
		plugin.Int(keyCommandsPerMinute, "Commands per minute").Range(1, 120).Default(20).
			Describe("How many commands and button presses one account may send per minute."),
		plugin.Bool(keyNotifyGrab, "Tell me when a release is grabbed").Default(false),
		plugin.Bool(keyNotifyImport, "Tell me when something is imported").Default(false),
		plugin.Bool(keyNotifyFailed, "Tell me when a download fails").Default(false),
		plugin.Bool(keyNotifyHealth, "Tell me when an integration stops working").Default(false),
		plugin.Enum(keyMarks, "Message marks", abi.Option{Value: abi.MarksEmoji, Label: "Emoji"},
			abi.Option{Value: abi.MarksText, Label: "Character art"}).Default(abi.MarksEmoji).
			Describe("The symbols the messages use. Character art shows on clients without colour emoji."),
	)
	s.Groups = []abi.Group{
		plugin.Group("Connection", keyToken, keyAPIURL, keyPollSeconds),
		plugin.Group("Who may use it", keyAllowedUsers, keyCommandsPerMinute),
		plugin.Group("Notifications", keyNotifyGrab, keyNotifyImport, keyNotifyFailed, keyNotifyHealth),
		plugin.Group("Messages", keyMarks),
	}
	s.Actions = []abi.Action{plugin.Action("test", "Check the bot"), plugin.Action("pair", "Pair a phone"),
		plugin.Action("unpair", "Forget paired users")}
	return s
}

func init() { chatbot.Serve(bot{}) }

func main() { plugin.Main(manifest) }
