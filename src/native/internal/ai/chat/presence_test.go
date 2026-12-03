package chat

import (
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/effects"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// TestOnlyATurnTheHumanTypedIsTheUsers: a turn's tool calls inherit its context, so only typed text may ask.
func TestOnlyATurnTheHumanTypedIsTheUsers(t *testing.T) {
	typed := protocol.WithRequestMethod(turnContext(true), protocol.MethodProgram)
	if effects.PresenceOf(typed) != effects.PresenceUser {
		t.Fatal("a turn the human typed is not the user's")
	}
	other := protocol.WithRequestMethod(turnContext(false), protocol.MethodProgram)
	if effects.PresenceOf(other) != effects.PresenceBackground {
		t.Fatal("a turn nobody typed is the user's")
	}
}
