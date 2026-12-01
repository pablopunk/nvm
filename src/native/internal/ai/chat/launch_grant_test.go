package chat

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/backend"
	"github.com/pablopunk/nvm/native/internal/fixtures"
)

// onceGrant stands in for the launch grant: it lets one call run unasked when its message is "open it".
type onceGrant struct{ spent atomic.Bool }

func (g *onceGrant) Waive(_ backend.ToolCall, tool agent.Tool) (agent.Tool, bool) {
	return tool, g.spent.CompareAndSwap(false, true)
}

// grantingTools is a confirming tool and a waiver factory that records each message it is built from.
func grantingTools(t *testing.T, runs *atomic.Int32, seen *[]string) Toolset {
	tools := toolsOf(t, deleteTool(runs))
	tools.Waiver = func(message string) agent.Waiver {
		*seen = append(*seen, message)
		if message != "open it" {
			return nil
		}
		return &onceGrant{}
	}
	return tools
}

func openCall(id string) fixtures.ScriptedReply {
	return fixtures.ToolCallReply("", fixtures.ToolCall{ID: id, Name: "delete", Arguments: []string{`{"text":"it"}`}})
}

// refuseTheWaitingCall waits for the chat's question, refuses it and lets the turn settle.
func (f *fixture) refuseTheWaitingCall(chatID string) {
	f.t.Helper()
	deadline := time.After(watchdog)
	for {
		f.q.drain()
		if f.svc.Awaiting(chatID) {
			break
		}
		select {
		case <-f.q.notify:
		case <-deadline:
			f.t.Fatal("the chat never asked")
		}
	}
	if err := f.svc.Decide(chatID, false); err != nil {
		f.t.Fatalf("Decide: %v", err)
	}
	f.awaitTurn(chatID)
}

func lastAssistantIndex(messages []Message) int {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Author == AuthorAssistant {
			return i
		}
	}
	return -1
}

// A typed message spends its grant once; Ask Again and Retry in New Chat replay the message without a grant, so both ask.
func TestReplayingATypedMessageNeverGrantsItsLaunchAgain(t *testing.T) {
	var runs atomic.Int32
	var seen []string
	backend := fixtures.NewScriptedBackend(openCall("d1"), fixtures.TextReply("Opened."),
		openCall("d2"), fixtures.TextReply("Okay."), openCall("d3"), fixtures.TextReply("Okay."))
	f := newScriptedFixture(t, grantingTools(t, &runs, &seen), backend)
	chat := f.newChat()
	if err := f.svc.SendTyped(chat.ID, "open it"); err != nil {
		t.Fatal(err)
	}
	f.awaitTurn(chat.ID)
	if runs.Load() != 1 || hasToolWith(f.messages(chat.ID), StatusAwaiting) {
		t.Fatalf("the typed launch ran %d times; want once, unasked", runs.Load())
	}
	if err := f.svc.Regenerate(chat.ID); err != nil {
		t.Fatal(err)
	}
	f.refuseTheWaitingCall(chat.ID)
	source, _ := f.svc.Chat(chat.ID)
	fork, err := f.svc.ForkReply(source, lastAssistantIndex(source.Messages))
	if err != nil {
		t.Fatalf("ForkReply: %v", err)
	}
	f.refuseTheWaitingCall(fork.ID)
	if runs.Load() != 1 {
		t.Fatalf("the launch ran %d times; want only the typed one", runs.Load())
	}
	if len(seen) != 1 || seen[0] != "open it" {
		t.Fatalf("the grant read %q; want only the typed message", seen)
	}
}

// A message sent any way but typed, such as by an extension that seeds a chat, grants nothing: its launch asks.
func TestAMessageThatWasNotTypedGrantsNothing(t *testing.T) {
	var runs atomic.Int32
	var seen []string
	backend := fixtures.NewScriptedBackend(openCall("d1"), fixtures.TextReply("Okay."))
	f := newScriptedFixture(t, grantingTools(t, &runs, &seen), backend)
	chat := f.newChat()
	if err := f.svc.Send(chat.ID, "open it"); err != nil {
		t.Fatal(err)
	}
	f.refuseTheWaitingCall(chat.ID)
	if runs.Load() != 0 || len(seen) != 0 {
		t.Fatalf("a sent message ran %d launches and built %d grants; want none", runs.Load(), len(seen))
	}
}
