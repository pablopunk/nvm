package app

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/backend"
	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// toolRowCanary is what a call's internals can carry: the model's call ID, its arguments, a nested note's title in its
// question, its result and its error.
const toolRowCanary = "canary-7c2e-tool-row"

// liveToolRows is a public chat's live transcript: a program row and its nested note question, waiting.
func liveToolRows() []chat.Message {
	program := "id-" + toolRowCanary
	return []chat.Message{
		{Author: chat.AuthorUser, Text: "Save my clipboard as a note", Status: chat.StatusComplete},
		{Author: chat.AuthorAssistant, Status: chat.StatusComplete, Calls: []backend.ToolCall{{ID: program, Type: "function",
			Function: backend.ToolFunction{Name: "run_program", Arguments: `{"code":"` + toolRowCanary + `"}`}}}},
		{Author: chat.AuthorTool, Text: toolRowCanary, Status: chat.StatusRunning,
			Tool: &chat.ToolRun{CallID: program, Name: "run_program", Label: "Running a program", Input: toolRowCanary, Outcome: toolRowCanary}},
		{Author: chat.AuthorTool, Status: chat.StatusAwaiting, Tool: &chat.ToolRun{CallID: program + ":1", ParentID: program,
			Name: "run_program.step", Label: "Creating a note", Input: "Create note “" + toolRowCanary + "”", ApprovalToken: toolRowCanary}},
		{Author: chat.AuthorTool, Text: toolRowCanary, Status: chat.StatusFailed,
			Tool: &chat.ToolRun{CallID: "id-2-" + toolRowCanary, Name: "unknown_tool", Outcome: toolRowCanary}},
	}
}

// Another extension reads a chat's tool rows, a nested note question that waits included, as the catalog name and
// status under host IDs: no model ID, argument, question, result, error or approval handle. The host's chat view reads
// them whole.
func TestExtensionsReadToolRowsAsNameAndStatusOnly(t *testing.T) {
	shown := extensionFacingMessages(liveToolRows())
	if raw, _ := json.Marshal(shown); strings.Contains(string(raw), toolRowCanary) {
		t.Fatalf("an extension read a tool row's internals: %s", raw)
	}
	want := []api.ChatTool{
		{Name: "run_program", Status: "running", CallID: "tool-1"},
		{Name: "run_program.step", Status: "waiting", CallID: "tool-1.1"},
		{Name: "unknown_tool", Status: "failed", CallID: "tool-2"},
	}
	var got []api.ChatTool
	for _, message := range shown {
		if message.Tool != nil {
			got = append(got, *message.Tool)
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("tool rows = %+v, want %+v", got, want)
	}
	whole, _ := json.Marshal(hostChatViewMessages(liveToolRows()))
	if !strings.Contains(string(whole), "Create note “"+toolRowCanary) || !strings.Contains(string(whole), `"approvalToken":"`+toolRowCanary) {
		t.Fatalf("the host's chat view lost the waiting question: %s", whole)
	}
}

// twoStepsNamedCall0 is a native reply whose model named the call of each of two steps call_0, the second one with a
// nested note step.
func twoStepsNamedCall0() []chat.Message {
	call := backend.ToolCall{ID: "call_0", Type: "function", Function: backend.ToolFunction{Name: "run_program", Arguments: "{}"}}
	return []chat.Message{
		{Author: chat.AuthorUser, Text: "Save it twice", Status: chat.StatusComplete},
		{Author: chat.AuthorAssistant, Status: chat.StatusComplete, Calls: []backend.ToolCall{call}},
		{Author: chat.AuthorTool, Status: chat.StatusComplete, Tool: &chat.ToolRun{CallID: "call_0", Name: "run_program"}},
		{Author: chat.AuthorAssistant, Status: chat.StatusComplete, Calls: []backend.ToolCall{call}},
		{Author: chat.AuthorTool, Status: chat.StatusRunning, Tool: &chat.ToolRun{CallID: "call_0", Name: "run_program"}},
		{Author: chat.AuthorTool, Status: chat.StatusAwaiting, Tool: &chat.ToolRun{CallID: "call_0:1", ParentID: "call_0", Name: "run_program.step"}},
	}
}

// Each row reads its own host ID though the model repeated a call ID across steps, and a nested step reads the ID of
// the row it runs under in its own reply.
func TestExtensionsReadOneIDPerToolRowWhenTheModelRepeatsCallIDs(t *testing.T) {
	var got []api.ChatTool
	for _, message := range extensionFacingMessages(twoStepsNamedCall0()) {
		if message.Tool != nil {
			got = append(got, *message.Tool)
		}
	}
	want := []api.ChatTool{
		{Name: "run_program", Status: "done", CallID: "tool-1"},
		{Name: "run_program", Status: "running", CallID: "tool-2"},
		{Name: "run_program.step", Status: "waiting", CallID: "tool-2.1"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("tool rows = %+v, want %+v", got, want)
	}
}
