package app

import (
	"testing"

	"github.com/pablopunk/nvm/native/internal/features/toolservers"
)

// TestTheAccessQuestionNamesTheExtensionByTitleAndIDWithHiddenCharactersWrittenOut: a title or a tool name that hides
// a bidirectional mark or a line break shows it written out, and the id always follows the title.
func TestTheAccessQuestionNamesTheExtensionByTitleAndIDWithHiddenCharactersWrittenOut(t *testing.T) {
	requester := mcpRequester{title: "Weather‮", installation: toolservers.ExtensionInstallation{ID: "acme.weather", Revision: "r"}}
	offer := toolservers.AccessOffer{ServerID: "fixture", Tool: toolservers.ToolDefinition{Name: "add\nwipe"}}
	got := mcpAccessQuestion(requester, offer)
	want := `Allow "Weather‮" ("acme.weather") to use "add\nwipe"`
	if got != want {
		t.Fatalf("question = %s, want %s", got, want)
	}
}
