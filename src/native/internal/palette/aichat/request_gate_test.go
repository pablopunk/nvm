package aichat

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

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

// narrowRowWidth is narrower than the chat half of the split builder (palette.SplitWidth / 2), so a request of under
// compactRequestRunes wraps past two lines.
const narrowRowWidth = 320

// TestAWholeRequestWrapsInsteadOfBeingClippedOnANarrowRow: a request the row shows whole, with Allow beside it, is
// laid out on as many lines as the width needs; it is never cut to two lines that would hide its end.
func TestAWholeRequestWrapsInsteadOfBeingClippedOnANarrowRow(t *testing.T) {
	request := strings.TrimSpace(strings.Repeat("argument ", 13))
	if _, cut := compactRequest(request); cut {
		t.Fatal("the request must fit compactRequestRunes for this test")
	}
	line := renderedRequestHeight(t, goldenWidth, "short request")
	wrapped := renderedRequestHeight(t, narrowRowWidth, request)
	if wrapped < 2.5*line {
		t.Fatalf("the request is %.0f high on a narrow row, one line is %.0f; want every wrapped line shown", wrapped, line)
	}
}

// renderedRequestHeight draws a chat whose question waits with request at width and returns the request's height.
func renderedRequestHeight(t *testing.T, width int, request string) float32 {
	t.Helper()
	x := NewExtensionChat(nil, func() time.Time { return goldenNow })
	x.SetSpec(ExtensionChatSpec{Title: "Chat", Allow: func(search.Host, string) {}, Messages: []chat.Message{
		user("do it"),
		{Author: chat.AuthorTool, Status: chat.StatusAwaiting, Tool: &chat.ToolRun{CallID: "c1", Name: "add_mcp_server", Label: "add_mcp_server", Input: request, ApprovalToken: "q1"}},
	}})
	r := newRig(t, nil)
	r.open(x.View())
	tester := ui.NewTester(r.palette.View, float32(width), goldenHeight)
	tester.Frame()
	rect, ok := tester.Find(request)
	if !ok {
		t.Fatalf("the row does not show %q; texts %q", request, tester.Texts())
	}
	if !tester.HasText("Allow") {
		t.Fatalf("Allow is not offered beside a request shown whole; texts %q", tester.Texts())
	}
	return rect.H
}
