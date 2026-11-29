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
	keyToken        = "token"
	keyAPIURL       = "apiUrl"
	keyAllowedUsers = "allowedUsers"
	keyPollSeconds  = "pollSeconds"
)

// defaultAPI is Telegram's Bot API; a self-hosted Bot API server can replace it.
const defaultAPI = "https://api.telegram.org"

// manifest is plugin.json.
var manifest = plugin.Manifest{
	ID: "telegram", Name: "Telegram", Version: "0.1.0", Kind: abi.KindChatbot, ABIVersion: abi.Version,
	Description: "Talk to lootarr from Telegram: pair your account with a one-time code, then ask what is downloading.",
	Author:      "lootarr", License: "AGPL-3.0-or-later", Homepage: "https://github.com/jrand0m/lootarr",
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
	)
	s.Groups = []abi.Group{
		plugin.Group("Connection", keyToken, keyAPIURL, keyPollSeconds),
		plugin.Group("Who may use it", keyAllowedUsers),
	}
	s.Actions = []abi.Action{plugin.Action("test", "Check the bot"), plugin.Action("pair", "Pair a phone"),
		plugin.Action("unpair", "Forget paired users")}
	return s
}

func init() {
	chatbot.Serve(bot{})
	plugin.OnAction(action)
}

func main() { plugin.Main(manifest) }
