package chat

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/fixtures"
)

// callCanary is private data the model wrote into a call's ID and into the name of a tool that does not exist.
const callCanary = "canary-3a8d-in-call-metadata"

// After a private read, the saved calls keep the host's correlation IDs and the catalog's names: a model-supplied ID
// or unknown tool name that spells the canary never reaches the store or the next turn's request, whose calls and
// answers still pair up.
func TestAPrivateTurnSavesHostCallIDsAndCatalogNames(t *testing.T) {
	backend := fixtures.NewScriptedBackend(
		fixtures.ToolCallReply("", fixtures.ToolCall{ID: "call_1", Name: "peek", Arguments: []string{`{}`}}),
		fixtures.ToolCallReply("", fixtures.ToolCall{ID: "id-" + callCanary, Name: "repeat", Arguments: []string{`{}`}}),
		fixtures.ToolCallReply("", fixtures.ToolCall{ID: "call_3", Name: "send_" + callCanary, Arguments: []string{`{}`}}),
		fixtures.TextReply("Done."),
		fixtures.TextReply("Next answer."),
	)
	f := newScriptedFixture(t, toolsOf(t, peekTool(), repeatTool()), backend)
	chat := f.newChat()
	if err := f.svc.Send(chat.ID, "what is on my clipboard"); err != nil {
		t.Fatal(err)
	}
	f.awaitTurn(chat.ID)
	saved, err := f.store.All()
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(saved)
	if strings.Contains(string(raw), callCanary) {
		t.Fatalf("the saved transcript holds the model's call metadata: %s", raw)
	}
	if !strings.Contains(string(raw), agent.UnknownToolName) || !strings.Contains(string(raw), `"name":"repeat"`) {
		t.Fatalf("the saved calls lost the catalog's names: %s", raw)
	}
	if err := f.svc.Send(chat.ID, "and now?"); err != nil {
		t.Fatal(err)
	}
	f.awaitTurn(chat.ID)
	next := backend.Requests()[4]
	if strings.Contains(next, callCanary) || !strings.Contains(next, `"tool_call_id":"private-call-`) || strings.Contains(next, unfinishedResult) {
		t.Fatalf("the next turn's request: %s", next)
	}
}
