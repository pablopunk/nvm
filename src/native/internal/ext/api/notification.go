package api

import (
	"errors"
	"fmt"
	"strings"
)

// Notification is an operating-system notification. Action says what a click on it does; without one the click only
// dismisses it.
type Notification struct {
	Title  string              `json:"title"`
	Body   string              `json:"body,omitempty"`
	Action *NotificationAction `json:"action,omitempty"`
}

// NotificationAction is what a click on a notification does: it runs one command of the extension that posted it, as
// `nvm run` does, with Arguments as its launch arguments. The command must declare those arguments (see
// CommandArgument), and a command that shows a view opens the palette on it. The host keeps the action and gives the
// notification only an opaque identifier, so the action is never part of what the system shows or stores, and a click
// can run nothing but a command of the extension that posted it.
type NotificationAction struct {
	Command   string            `json:"command"`
	Arguments map[string]string `json:"arguments,omitempty"`
}

// Validate checks that the action names a command of the posting extension by its bare id, without an extension
// prefix, and that its arguments are within the command argument bounds. The host also refuses a command the extension
// does not declare.
func (a NotificationAction) Validate() error {
	if a.Command == "" {
		return errors.New("a notification action needs a command")
	}
	if strings.Contains(a.Command, ":") {
		return errors.New("a notification action names a command of its own extension by its bare id, without \":\"")
	}
	if len(a.Arguments) > MaxCommandArguments {
		return fmt.Errorf("a notification action passes at most %d arguments", MaxCommandArguments)
	}
	for name, value := range a.Arguments {
		if name == "" || len(name) > MaxCommandArgumentNameBytes || len(value) > MaxCommandArgumentValueBytes {
			return errors.New("a notification action argument is empty or too long")
		}
	}
	return nil
}
