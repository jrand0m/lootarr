// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package abi

// KindChatbot is the chat-bot extension point: a module that connects
// lootarr to one chat platform. The module only translates: it fetches
// updates (one bounded long-poll request per call), sends or edits messages
// and renders lootarr's platform-neutral messages into the platform's
// format. lootarr runs the loop, keeps the cursor, the outbox and the
// conversation, and decides who may talk to it.
const KindChatbot = "chatbot"

// Chat-bot operations.
const (
	// OpChatSetup returns the instance's settings as ChatSetup.
	OpChatSetup = "chat_setup"
	// OpChatPoll fetches updates (ChatPollRequest → ChatPollResponse). It is
	// the one operation the host lets run past the call limit: by the wait it
	// asks for.
	OpChatPoll = "chat_poll"
	// OpChatSend sends or edits one message (ChatSendRequest → ChatSendResponse).
	OpChatSend = "chat_send"
	// OpChatAnswer acknowledges a button press (ChatAnswerRequest), with an
	// optional short notice for the user.
	OpChatAnswer = "chat_answer"
	// OpChatFeedback tells the user how an update is getting on
	// (ChatFeedbackRequest). Optional: a module without it answers
	// unsupported, and the host then acknowledges presses with OpChatAnswer.
	OpChatFeedback = "chat_feedback"
)

// ChatbotRequired are the operations every chat-bot module answers.
var ChatbotRequired = []string{OpTest, OpChatSetup, OpChatPoll, OpChatSend, OpChatAnswer}

// ChatSetup is what the host reads from the instance's settings.
type ChatSetup struct {
	// AllowedUsers may use the bot without pairing (config-as-code).
	AllowedUsers []int64 `json:"allowedUsers,omitempty"`
	// PollSeconds is how long one poll waits for updates.
	PollSeconds int `json:"pollSeconds"`
	// MaxText is the platform's limit of characters in one message.
	MaxText int `json:"maxText"`
	// CommandsPerMinute limits each user's commands and button presses.
	CommandsPerMinute int `json:"commandsPerMinute,omitempty"`
	// Notify names the notification groups to send: grab, import,
	// downloadFailed, health.
	Notify []string `json:"notify,omitempty"`
	// Marks names the family of symbols the messages use: emoji, or text
	// for plain symbols every font shows. Empty means emoji.
	Marks string `json:"marks,omitempty"`
}

// Families of message marks.
const (
	MarksEmoji = "emoji"
	MarksText  = "text"
)

// Notification groups a chat bot can send.
const (
	NotifyGrab           = "grab"
	NotifyImport         = "import"
	NotifyDownloadFailed = "downloadFailed"
	NotifyHealth         = "health"
)

// ChatPollRequest asks for updates with ids from Offset on, waiting up to
// WaitSeconds for the first one.
type ChatPollRequest struct {
	Offset      int64 `json:"offset"`
	WaitSeconds int   `json:"waitSeconds"`
	Limit       int   `json:"limit,omitempty"`
}

// ChatPollResponse holds the updates, oldest first.
type ChatPollResponse struct {
	Updates []ChatUpdate `json:"updates"`
}

// Update types.
const (
	UpdateMessage = "message" // a new text message
	UpdateEdited  = "edited"  // an edited message (never run as a command)
	UpdateButton  = "button"  // a button press
	UpdateOther   = "other"   // anything else; only its id matters
)

// ChatUpdate is one incoming event. IDs increase; the host asks for the
// next id after the last one it handled.
type ChatUpdate struct {
	ID        int64  `json:"id"`
	Type      string `json:"type"`
	ChatID    int64  `json:"chatId,omitempty"`
	UserID    int64  `json:"userId,omitempty"`
	Text      string `json:"text,omitempty"`
	MessageID int64  `json:"messageId,omitempty"`
	ButtonID  string `json:"buttonId,omitempty"`
	Data      string `json:"data,omitempty"`
	// Buttons are the keyboard of the message a press was on, as the
	// platform reports it; empty when it does not say.
	Buttons [][]ChatButton `json:"buttons,omitempty"`
}

// Span styles: a closed set.
const (
	StylePlain  = ""
	StyleBold   = "bold"
	StyleItalic = "italic"
	StyleCode   = "code"
	StyleLink   = "link" // the text links to URL (https only)
)

// ChatSpan is plain text with one style; the module escapes the text.
type ChatSpan struct {
	Text  string `json:"text"`
	Style string `json:"style,omitempty"`
	URL   string `json:"url,omitempty"` // StyleLink only
}

// ChatButton is one inline button: Data comes back in a button update, or,
// when URL is set (https only), the button opens that page.
type ChatButton struct {
	Label string `json:"label"`
	Data  string `json:"data,omitempty"`
	URL   string `json:"url,omitempty"`
}

// ChatPhoto is the one picture of a message; its lines become the caption.
type ChatPhoto struct {
	// Source is the picture's address for lootarr; modules ignore it.
	Source string `json:"source,omitempty"`
	// Data is the image (JPEG or PNG) to upload.
	Data []byte `json:"data,omitempty"`
	// Keep says the message being edited already shows this picture: edit
	// only its caption and buttons.
	Keep bool `json:"keep,omitempty"`
}

// ChatMessage is a platform-neutral message: lines of spans and rows of
// buttons, with an optional picture. It holds no markup.
type ChatMessage struct {
	Lines   [][]ChatSpan   `json:"lines"`
	Buttons [][]ChatButton `json:"buttons,omitempty"`
	Photo   *ChatPhoto     `json:"photo,omitempty"`
}

// ChatSendRequest sends Message to ChatID, or edits EditMessageID there.
type ChatSendRequest struct {
	ChatID        int64       `json:"chatId"`
	EditMessageID int64       `json:"editMessageId,omitempty"`
	Message       ChatMessage `json:"message"`
}

// ChatSendResponse names the sent (or edited) message.
type ChatSendResponse struct {
	MessageID int64 `json:"messageId"`
}

// ChatAnswerRequest acknowledges the button press ButtonID; Text, when set,
// is shown briefly to the user.
type ChatAnswerRequest struct {
	ButtonID string `json:"buttonId"`
	Text     string `json:"text,omitempty"`
}

// Feedback states: how the handling of one update is getting on.
const (
	FeedbackReceived = "received" // taken; work starts now
	FeedbackWorking  = "working"  // still working (repeated while it lasts)
	FeedbackDone     = "done"     // finished; put back what working changed
	FeedbackFailed   = "failed"   // stopped without a result; put back what working changed
)

// ChatFeedbackRequest tells the user about the update in ChatID: ButtonID
// names a press to acknowledge (received), MessageID a message whose
// keyboard becomes Buttons (busy while working, its own again when done or
// failed). Text is a short notice the platform may show briefly. A platform
// shows what it can and ignores the rest.
type ChatFeedbackRequest struct {
	State     string         `json:"state"`
	ChatID    int64          `json:"chatId"`
	MessageID int64          `json:"messageId,omitempty"`
	ButtonID  string         `json:"buttonId,omitempty"`
	Text      string         `json:"text,omitempty"`
	Buttons   [][]ChatButton `json:"buttons,omitempty"`
}
