//go:build rig

package rigtest

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/backend"
	"github.com/pablopunk/nvm/native/internal/fixtures"
)

const (
	capabilitiesTool      = "describe_capabilities"
	aiCapabilitiesRead    = "CAPABILITIES-READ-MARK"
	aiCapabilityExampleOK = "CAPABILITY-EXAMPLE-RAN-MARK"
	notesExampleTitle     = "Packing list"
)

// TestJourneyAIReadsTheCapabilityIndexThenRunsItsExample: the model asks for the Notes entry of the capability index,
// which runs without a question, and reads the methods, their classes and the example. The next turn runs that example,
// copied from what the model received, through run_program, and the host's journal reports the note the store created.
func TestJourneyAIReadsTheCapabilityIndexThenRunsItsExample(t *testing.T) {
	app, fake := launchSignedInWithScript(t, "", scriptOf(capabilitiesTurn(t, "Notes", aiCapabilitiesRead)))

	askFirstQuestion(t, app, "What can you do with my notes")
	waitForTurnEnd(t, app, aiCapabilitiesRead)
	modelReceived(t, fake, "## ctx.Notes()", "destructive: Delete", "Example, Create a note")
	shoot(t, app, "ai-capabilities-1-index-read-without-asking")

	example := indexExampleTheModelReceived(t, fake)
	fake.SetScript(programTurn(t, "call_capability_example", example, aiCapabilityExampleOK)...)
	askFollowUp(t, app, "Make me a packing list note")
	waitForTurnEnd(t, app, aiCapabilityExampleOK)
	modelReceived(t, fake, "created note", notesExampleTitle)
	shoot(t, app, "ai-capabilities-2-example-ran")
}

// capabilitiesTurn is one scripted turn: the model reads the index of service, then says done.
func capabilitiesTurn(t *testing.T, service, done string) []fixtures.ScriptedReply {
	t.Helper()
	args, err := json.Marshal(map[string]string{"service": service})
	must(t, err)
	call := fixtures.ToolCall{ID: "call_capabilities", Name: capabilitiesTool, Arguments: []string{string(args)}}
	return []fixtures.ScriptedReply{fixtures.ToolCallReply("", call), fixtures.TextReply(done)}
}

// indexExampleTheModelReceived is the example program in the newest tool result the model read, as a model copies it.
func indexExampleTheModelReceived(t *testing.T, fake *FakeBackend) string {
	t.Helper()
	var request struct {
		Messages []backend.Message `json:"messages"`
	}
	must(t, json.Unmarshal([]byte(lastProgramResult(t, fake)), &request))
	for index := len(request.Messages) - 1; index >= 0; index-- {
		message := request.Messages[index]
		var text string
		if message.Role != backend.RoleTool || json.Unmarshal(message.Content, &text) != nil {
			continue
		}
		if _, afterTitle, found := strings.Cut(text, "\nExample, "); found {
			_, body, _ := strings.Cut(afterTitle, ":\n")
			return strings.TrimSpace(body)
		}
	}
	t.Fatal("the model received no capability index with an example")
	return ""
}
