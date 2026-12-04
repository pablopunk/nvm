package chat

import (
	"context"
	"encoding/json"
	"sync"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/ext/effects"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/fixtures"
)

// presenceTool records, for each run, whether a desktop effect it reached could ask the user.
type presenceTool struct {
	mu   sync.Mutex
	seen []effects.Presence
}

func (p *presenceTool) tool() agent.Tool {
	return agent.Tool{
		Name: "probe", Label: "Probing", Schema: json.RawMessage(`{"type":"object"}`),
		Run: func(ctx context.Context, _ json.RawMessage) (agent.Result, error) {
			p.mu.Lock()
			defer p.mu.Unlock()
			p.seen = append(p.seen, effects.PresenceOf(protocol.WithRequestMethod(ctx, protocol.MethodProgram)))
			return agent.Result{Text: "probed"}, nil
		},
	}
}

func (p *presenceTool) last(t *testing.T) effects.Presence {
	t.Helper()
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.seen) == 0 {
		t.Fatal("the tool never ran")
	}
	return p.seen[len(p.seen)-1]
}

// probeTurns is a backend whose every turn calls the probe once and then answers.
func probeTurns(turns int) *fixtures.ScriptedBackend {
	var replies []fixtures.ScriptedReply
	for range turns {
		replies = append(replies, fixtures.ToolCallReply("", fixtures.ToolCall{ID: "call", Name: "probe", Arguments: []string{`{}`}}), fixtures.TextReply("done"))
	}
	return fixtures.NewScriptedBackend(replies...)
}

func presenceFixture(t *testing.T, turns int) (*fixture, *presenceTool) {
	t.Helper()
	probe := &presenceTool{}
	return newScriptedFixture(t, toolsOf(t, probe.tool()), probeTurns(turns)), probe
}

func TestTextTheHumanTypedMakesTheTurnTheUsers(t *testing.T) {
	f, probe := presenceFixture(t, 1)
	chat := f.newChat()
	if err := f.svc.SendTypedByUser(chat.ID, "quit Slack", nil); err != nil {
		t.Fatal(err)
	}
	f.awaitTurn(chat.ID)
	if probe.last(t) != effects.PresenceUser || !f.messages(chat.ID)[0].TypedByUser {
		t.Fatal("a typed message did not make its turn the user's")
	}
}

// TestAPromptNobodyTypedIsBackground: an extension's opening prompt or chat action sends without the typed mark.
func TestAPromptNobodyTypedIsBackground(t *testing.T) {
	f, probe := presenceFixture(t, 1)
	chat := f.newChat()
	if err := f.svc.SendWithImages(chat.ID, "quit Slack", nil); err != nil {
		t.Fatal(err)
	}
	f.awaitTurn(chat.ID)
	if probe.last(t) != effects.PresenceBackground || f.messages(chat.ID)[0].TypedByUser {
		t.Fatal("a prompt nobody typed made its turn the user's")
	}
}

func TestARegenerateIsBackgroundEvenAfterTypedText(t *testing.T) {
	f, probe := presenceFixture(t, 2)
	chat := f.newChat()
	if err := f.svc.SendTypedByUser(chat.ID, "quit Slack", nil); err != nil {
		t.Fatal(err)
	}
	f.awaitTurn(chat.ID)
	if err := f.svc.Regenerate(chat.ID); err != nil {
		t.Fatal(err)
	}
	f.awaitTurn(chat.ID)
	if probe.last(t) != effects.PresenceBackground {
		t.Fatal("a regenerated turn was the user's")
	}
}

func TestARetryIsBackgroundEvenAfterTypedText(t *testing.T) {
	f, probe := presenceFixture(t, 2)
	chat := f.newChat()
	if err := f.svc.SendTypedByUser(chat.ID, "quit Slack", nil); err != nil {
		t.Fatal(err)
	}
	f.awaitTurn(chat.ID)
	current, _ := f.svc.Chat(chat.ID)
	fork, err := f.svc.ForkReply(current, len(current.Messages)-1)
	if err != nil {
		t.Fatal(err)
	}
	f.awaitTurn(fork.ID)
	if probe.last(t) != effects.PresenceBackground {
		t.Fatal("a retried turn was the user's")
	}
}

// TestAskAgainAndRetryTheUserChoseAreTheUsersTurns: Regenerate and Retry chosen in the chat page start the user's turn,
// as a typed send does; the same calls from any other path stay background.
func TestAskAgainAndRetryTheUserChoseAreTheUsersTurns(t *testing.T) {
	f, probe := presenceFixture(t, 5)
	chat := f.newChat()
	if err := f.svc.SendWithImages(chat.ID, "quit Slack", nil); err != nil {
		t.Fatal(err)
	}
	f.awaitTurn(chat.ID)
	if err := f.svc.Regenerate(chat.ID); err != nil {
		t.Fatal(err)
	}
	f.awaitTurn(chat.ID)
	if probe.last(t) != effects.PresenceBackground {
		t.Fatal("a regenerate nobody chose made its turn the user's")
	}
	if err := f.svc.RegenerateByUser(chat.ID); err != nil {
		t.Fatal(err)
	}
	f.awaitTurn(chat.ID)
	if probe.last(t) != effects.PresenceUser {
		t.Fatal("Ask Again the user chose did not make its turn the user's")
	}
	source, _ := f.svc.Chat(chat.ID)
	answer := lastAnswerIndex(t, source.Messages)
	fork, err := f.svc.ForkReplyByUser(source, answer)
	if err != nil {
		t.Fatal(err)
	}
	f.awaitTurn(fork.ID)
	if probe.last(t) != effects.PresenceUser {
		t.Fatal("Retry the user chose did not make its turn the user's")
	}
	source, _ = f.svc.Chat(chat.ID)
	background, err := f.svc.ForkReply(source, lastAnswerIndex(t, source.Messages))
	if err != nil {
		t.Fatal(err)
	}
	f.awaitTurn(background.ID)
	if probe.last(t) != effects.PresenceBackground {
		t.Fatal("a retry nobody chose made its turn the user's")
	}
}

func lastAnswerIndex(t *testing.T, messages []Message) int {
	t.Helper()
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Author == AuthorAssistant {
			return i
		}
	}
	t.Fatal("the chat has no answer")
	return -1
}
