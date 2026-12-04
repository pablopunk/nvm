package extview

import (
	"reflect"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/builtins/aichats"
)

// againChats is the chat store as Ask Again sees it: it records whether each regenerate was the user's own choice.
type againChats struct {
	ChatPages
	byUser []bool
}

func (c *againChats) Regenerate(_ string, byUser bool) error {
	c.byUser = append(c.byUser, byUser)
	return nil
}

func askAgainAction() api.Action {
	return api.Action{Kind: api.ActionChat, Op: api.ChatAgain, Title: "Ask Again", Chat: &api.ChatAction{ChatID: "c1"}}
}

func againPage(extID string, chats *againChats) *Session {
	view := chatFixtureView()
	view.Actions = []api.Action{askAgainAction()}
	deps := Deps{Chats: chats, Invoke: func(string, api.Invocation, func(api.Result, *api.Failure)) {}}
	return NewSession(deps, extID, view)
}

// TestAskAgainInTheBuiltInChatPageIsTheUsersTurn: the built-in chat page's own Ask Again is the user's choice, like a
// typed send; the same action on another extension's page, or returned as a follow-up, is background.
func TestAskAgainInTheBuiltInChatPageIsTheUsersTurn(t *testing.T) {
	builtIn := &againChats{}
	findAction(againPage(aichats.ID, builtIn), "Ask Again").Run(&fakeHost{})
	other := &againChats{}
	findAction(againPage("acme.chat", other), "Ask Again").Run(&fakeHost{})
	followUp := &againChats{}
	againPage(aichats.ID, followUp).runFollowUp(&fakeHost{}, aichats.ID, askAgainAction(), 0)
	if !reflect.DeepEqual(builtIn.byUser, []bool{true}) || !reflect.DeepEqual(other.byUser, []bool{false}) || !reflect.DeepEqual(followUp.byUser, []bool{false}) {
		t.Fatalf("built-in %v, other extension %v, follow-up %v", builtIn.byUser, other.byUser, followUp.byUser)
	}
}

// TestRetryInTheBuiltInChatPageIsTheUsersTurn: the built-in chat page's Retry row is the user's choice; another
// extension's Retry is background.
func TestRetryInTheBuiltInChatPageIsTheUsersTurn(t *testing.T) {
	builtIn := &retryChats{result: "c2"}
	s, _ := retryPage(builtIn)
	findAction(s, "Retry message 2").Run(&fakeHost{})
	other := &retryChats{result: "c2"}
	deps := Deps{Chats: other, Invoke: func(string, api.Invocation, func(api.Result, *api.Failure)) {}}
	findAction(NewSession(deps, "acme.chat", retryView()), "Retry message 2").Run(&fakeHost{})
	if !reflect.DeepEqual(builtIn.byUser, []bool{true}) || !reflect.DeepEqual(other.byUser, []bool{false}) {
		t.Fatalf("built-in %v, other extension %v", builtIn.byUser, other.byUser)
	}
}
