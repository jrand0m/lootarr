package chat

import "strings"

// command is a parsed "/name arg" message.
type command struct{ name, arg string }

// parseCommand reads "/name arg" and "/name@bot arg"; names are matched
// without case. Text that is not a command answers false.
func parseCommand(text string) (command, bool) {
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, "/") {
		return command{}, false
	}
	head, arg, _ := strings.Cut(text[1:], " ")
	name, _, _ := strings.Cut(head, "@")
	if name == "" {
		return command{}, false
	}
	return command{name: strings.ToLower(name), arg: strings.TrimSpace(arg)}, true
}
