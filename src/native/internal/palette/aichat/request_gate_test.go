package aichat

import (
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/search"
)

// TestACutRequestIsAllowedOnlyAfterTheUserReadsItWhole: while part of the request is hidden on the row, the chat
// offers Show Full Request instead of Allow; once the user opened that question's request, Allow appears, and a new
// question with a cut request waits for its own reading.
func TestACutRequestIsAllowedOnlyAfterTheUserReadsItWhole(t *testing.T) {
	long := "Add the MCP server echo\nRuns /bin/echo-mcp " + strings.Repeat("\"--flag\" ", 40)
	x := waitingOn("add_mcp_server", long)
	x.spec.Allow = func(search.Host, string) {}
	if x.canAllow() || !x.requestNeedsReading() {
		t.Fatal("Allow was offered for a request the user could not see whole")
	}
	if hint := x.primaryKey(); hint == nil || hint.Title != showFullRequestTitle {
		t.Fatalf("footer = %+v, want Show Full Request", hint)
	}
	host := &pushHost{}
	x.openWaitingRequest(host)
	if len(host.pushed) == 0 || !x.canAllow() {
		t.Fatal("reading the whole request did not offer Allow")
	}
	allow := x.spec.Allow
	x.SetSpec(ExtensionChatSpec{Allow: allow, Messages: []chat.Message{
		user("again"),
		{Author: chat.AuthorTool, Status: chat.StatusAwaiting, Tool: &chat.ToolRun{CallID: "c2", Name: "add_mcp_server", Input: long, ApprovalToken: "q2"}},
	}})
	if x.canAllow() {
		t.Fatal("reading one question's request allowed the next one unread")
	}
}

// TestAShortRequestIsAllowedAtOnce: a request the row shows whole needs no extra step.
func TestAShortRequestIsAllowedAtOnce(t *testing.T) {
	x := waitingOn("open_url", "https://github.com/")
	x.spec.Allow = func(search.Host, string) {}
	if !x.canAllow() {
		t.Fatal("a short request was not allowed")
	}
}
