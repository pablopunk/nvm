package aichat

import (
	"strings"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/search"
)

// pushHost records the pages an action pushes and the toasts it shows.
type pushHost struct {
	search.Host
	pushed []*palette.View
	toasts []string
}

func (h *pushHost) Push(view any)    { h.pushed = append(h.pushed, view.(*palette.View)) }
func (h *pushHost) Toast(msg string) { h.toasts = append(h.toasts, msg) }

// waitingOn is a chat whose newest tool call, of the named tool, waits for the user with request.
func waitingOn(name, request string) *ExtensionChat {
	x := NewExtensionChat(nil, func() time.Time { return goldenNow })
	x.SetSpec(ExtensionChatSpec{Messages: []chat.Message{
		user("do it"),
		{Author: chat.AuthorTool, Status: chat.StatusAwaiting, Tool: &chat.ToolRun{CallID: "c1", Name: name, Label: name, Input: request, ApprovalToken: "q1"}},
	}})
	return x
}

// A long address and long multiline text stay whole in the reader the user opens before they answer, while the activity
// row shows a short form on one line and says that part is hidden.
func TestTheWholeRequestCanBeReadBeforeTheAnswer(t *testing.T) {
	longAddress := "https://example.com/upload?data=" + strings.Repeat("a1b2c3", 300)
	multiline := "first line\nsecond line\n" + strings.Repeat("secret ", 200) + "\nlast line"
	for name, c := range map[string]struct{ tool, request string }{
		"long address":   {"open_url", longAddress},
		"multiline text": {"copy_text", multiline},
	} {
		t.Run(name, func(t *testing.T) {
			x := waitingOn(c.tool, c.request)
			reader, ok := x.waitingRequest()
			if !ok || reader.text != c.request {
				t.Fatalf("the reader holds %d characters of %d", len(reader.text), len(c.request))
			}
			host := &pushHost{}
			findAction(t, x.actions(), "Show Full Request").Run(host)
			if len(host.pushed) != 1 || host.pushed[0].Body == nil || host.pushed[0].Title != humanToolLabel(c.tool, c.tool) {
				t.Fatalf("pushed %d pages; want the reader", len(host.pushed))
			}
			compact, cut := compactRequest(c.request)
			if !cut || strings.Contains(compact, "\n") {
				t.Fatalf("the row shows %q (cut %v); want one short line marked as cut", compact, cut)
			}
		})
	}
}

// A short request fits the row whole, and a call that does not wait for the user offers no reader.
func TestAShortOrSettledRequestNeedsNoReader(t *testing.T) {
	if compact, cut := compactRequest("https://github.com/"); cut || compact != "https://github.com/" {
		t.Fatalf("a short request showed as %q (cut %v)", compact, cut)
	}
	x := waitingOn("open_url", "https://github.com/")
	x.SetSpec(ExtensionChatSpec{Messages: []chat.Message{
		{Author: chat.AuthorTool, Status: chat.StatusRunning, Tool: &chat.ToolRun{Name: "open_url", Input: "https://github.com/"}},
	}})
	if x.showFullRequestAction() != nil {
		t.Fatal("a running call offered the reader")
	}
}

// Show Full Request built for one question is refused once another question waits, even one of the same call ID with
// the same request, so the user never reads one request and answers another.
func TestShowFullRequestForAnEarlierQuestionIsRefused(t *testing.T) {
	x := waitingOn("open_url", "https://github.com/")
	earlier := findAction(t, x.actions(), "Show Full Request")
	x.SetSpec(ExtensionChatSpec{Messages: []chat.Message{
		user("do it again"),
		{Author: chat.AuthorTool, Status: chat.StatusAwaiting, Tool: &chat.ToolRun{CallID: "c1", Name: "open_url", Label: "open_url", Input: "https://github.com/", ApprovalToken: "q2"}},
	}})
	host := &pushHost{}
	earlier.Run(host)
	if len(host.pushed) != 0 || len(host.toasts) != 1 || host.toasts[0] != errRequestNoLongerWaits {
		t.Fatalf("pushed %d pages with toasts %q; want the stale reader refused", len(host.pushed), host.toasts)
	}
}

// Show Full Request is refused once the chat store no longer waits on the question, as after the question timed out,
// even while the transcript the page shows still says it waits.
func TestShowFullRequestAfterTheQuestionTimedOutIsRefused(t *testing.T) {
	x := waitingOn("open_url", "https://github.com/")
	storeWaits := true
	spec := x.spec
	spec.QuestionWaits = func(token string) bool { return storeWaits && token == "q1" }
	x.SetSpec(spec)
	open := findAction(t, x.actions(), showFullRequestTitle)
	storeWaits = false
	host := &pushHost{}
	open.Run(host)
	if len(host.pushed) != 0 || len(host.toasts) != 1 || host.toasts[0] != errRequestNoLongerWaits {
		t.Fatalf("pushed %d pages with toasts %q; want the timed-out reader refused", len(host.pushed), host.toasts)
	}
}
