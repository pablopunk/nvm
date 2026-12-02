package aichats

import (
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// A program's nested step that ended last must not stop the transcript's refresh while the program still runs above it:
// the refused step of a run_program call left the chat stuck on "Running a program".
func TestTheTranscriptKeepsRefreshingWhileAProgramRunsAboveAnEndedStep(t *testing.T) {
	messages := []api.ChatMessage{
		{Role: "user", Content: "Bind clipboard history to a shortcut"},
		{Role: "assistant", Tool: &api.ChatTool{Name: "run_program", Status: "running"}},
		{Role: "assistant", Tool: &api.ChatTool{Name: "run_program.step", Status: "refused"}},
	}
	if !replyStreams(messages) {
		t.Fatal("the transcript stopped refreshing while the program still ran")
	}
	if view := chatView(nil, api.ChatDetail{ChatSummary: api.ChatSummary{ID: "chat"}, Messages: messages}); view.Refresh == nil {
		t.Fatal("the chat view has no refresh while the program still runs")
	}
}

// An earlier turn's tool row does not keep a finished chat refreshing.
func TestAFinishedChatStopsRefreshing(t *testing.T) {
	messages := []api.ChatMessage{
		{Role: "user", Content: "first"},
		{Role: "assistant", Tool: &api.ChatTool{Name: "run_program", Status: "running"}},
		{Role: "user", Content: "second"},
		{Role: "assistant", Content: "done"},
	}
	if replyStreams(messages) {
		t.Fatal("a finished reply still refreshes")
	}
}

// Between a tool call and its row the transcript shows only the reply that asked for it. The view must keep refreshing,
// and offer Stop, while the turn answers: a read_selection question that came after this gap never showed.
func TestAnAnsweringChatKeepsRefreshingBeforeTheToolRowArrives(t *testing.T) {
	messages := []api.ChatMessage{
		{Role: "user", Content: "what does my selected text say"},
		{Role: "assistant"},
	}
	detail := api.ChatDetail{ChatSummary: api.ChatSummary{ID: "chat", Status: api.ChatStatusAnswering}, Messages: messages}
	if view := chatView(nil, detail); view.Refresh == nil {
		t.Fatal("the chat view stopped refreshing while the turn still answers")
	}
	if !hasActionTitled(chatActions(detail), "Stop") {
		t.Fatal("an answering chat offers no Stop")
	}
	detail.Status = ""
	if view := chatView(nil, detail); view.Refresh != nil {
		t.Fatal("a settled chat still refreshes")
	}
}

func hasActionTitled(actions []api.Action, title string) bool {
	for _, action := range actions {
		if action.Title == title {
			return true
		}
	}
	return false
}
