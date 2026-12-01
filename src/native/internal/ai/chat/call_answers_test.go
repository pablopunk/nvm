package chat

import (
	"testing"

	"github.com/pablopunk/nvm/native/internal/backend"
)

func repeatedIDCall() backend.ToolCall {
	return backend.ToolCall{ID: "call_0", Type: "function", Function: backend.ToolFunction{Name: "peek", Arguments: "{}"}}
}

func repeatedIDRow(text string, private bool) Message {
	return Message{Author: AuthorTool, Status: StatusComplete, Text: text, Private: private, Tool: &ToolRun{CallID: "call_0", Name: "peek"}}
}

// nativeStepsWithRepeatedIDs is a native reply over two steps whose model named both calls call_0.
func nativeStepsWithRepeatedIDs(private bool) []Message {
	return []Message{
		{Author: AuthorUser, Text: "look twice", Status: StatusComplete},
		{Author: AuthorAssistant, Status: StatusComplete, Private: private, Calls: []backend.ToolCall{repeatedIDCall()}},
		repeatedIDRow("first", private),
		{Author: AuthorAssistant, Status: StatusComplete, Private: private, Calls: []backend.ToolCall{repeatedIDCall()}},
		repeatedIDRow("second", private),
		{Author: AuthorAssistant, Status: StatusComplete, Private: private, Text: "Done."},
		{Author: AuthorUser, Text: "and now?", Status: StatusComplete},
	}
}

// piReplyWithRepeatedIDs is a pi reply whose later call was attached to the reply that already closed, both named call_0.
func piReplyWithRepeatedIDs(private bool) []Message {
	return []Message{
		{Author: AuthorUser, Text: "look twice", Status: StatusComplete},
		{Author: AuthorAssistant, Status: StatusComplete, Private: private, Calls: []backend.ToolCall{repeatedIDCall(), repeatedIDCall()}},
		repeatedIDRow("first", private),
		repeatedIDRow("second", private),
		{Author: AuthorAssistant, Status: StatusComplete, Private: private, Text: "Done."},
		{Author: AuthorUser, Text: "and now?", Status: StatusComplete},
	}
}

// The next turn's request pairs each call with its own row's answer under an ID no other call has, though the model
// named every call call_0: on the native loop's steps and on pi's attached calls, in public and private chats.
func TestRequestPairsRepeatedCallIDsWithTheirOwnAnswers(t *testing.T) {
	shapes := map[string]func(bool) []Message{"native": nativeStepsWithRepeatedIDs, "pi": piReplyWithRepeatedIDs}
	for name, shape := range shapes {
		for _, private := range []bool{false, true} {
			turns := Request("system", Chat{Messages: shape(private)})[1:]
			answers := answersInOrder(t, turns)
			if len(answers) != 2 {
				t.Fatalf("%s private=%v: answers = %+v, want two", name, private, answers)
			}
			if answers[0].id == answers[1].id {
				t.Fatalf("%s private=%v: both calls replay as %q", name, private, answers[0].id)
			}
			if !private && (answers[0].text != `"first"` || answers[1].text != `"second"`) {
				t.Fatalf("%s: answers = %+v, want first then second", name, answers)
			}
			unfinished := string(backend.TextContent(unfinishedResult))
			if private && (answers[0].text == unfinished || answers[1].text == unfinished) {
				t.Fatalf("%s private: a call lost its row: %+v", name, answers)
			}
		}
	}
}

type replayedAnswer struct{ id, text string }

// answersInOrder checks that every tool answer follows the assistant message that made its call, and returns them.
func answersInOrder(t *testing.T, turns []backend.Message) []replayedAnswer {
	t.Helper()
	var answers []replayedAnswer
	var pending []string
	for _, turn := range turns {
		switch turn.Role {
		case backend.RoleAssistant:
			if len(pending) > 0 {
				t.Fatalf("calls %v have no answer", pending)
			}
			for _, call := range turn.ToolCalls {
				pending = append(pending, call.ID)
			}
		case backend.RoleTool:
			if len(pending) == 0 || pending[0] != turn.ToolCallID {
				t.Fatalf("answer %q does not answer the next call %v", turn.ToolCallID, pending)
			}
			pending = pending[1:]
			answers = append(answers, replayedAnswer{id: turn.ToolCallID, text: string(turn.Content)})
		}
	}
	return answers
}
