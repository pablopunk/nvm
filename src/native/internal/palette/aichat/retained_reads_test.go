package aichat

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/search"
)

// streamingOwner is the owner of a chat page as an extension's session is: it keeps the transcript, changes it as a reply
// streams in, and asks the palette to redraw after each change.
type streamingOwner struct {
	r        *rig
	messages []chat.Message
	allowed  []string
}

func (o *streamingOwner) spec() ExtensionChatSpec {
	return ExtensionChatSpec{Title: "Chat", Messages: slices.Clone(o.messages), KeyboardAllow: true,
		Send: func(_ search.Host, text string, _ chat.Attachments, _ func()) {
			o.messages = append(o.messages, user(text), chat.Message{Author: chat.AuthorAssistant, Status: chat.StatusStreaming})
		},
		Allow: func(_ search.Host, token string) { o.allowed = append(o.allowed, token) },
		Stop:  func(search.Host) {},
	}
}

// change edits the transcript and redraws the palette, as the owner's refresh after a streamed part does.
func (o *streamingOwner) change(tester *ui.Tester, edit func(newest *chat.Message)) {
	edit(&o.messages[len(o.messages)-1])
	o.r.palette.Redraw()
	tester.Frame()
}

// TestATypicalChatSessionReadsNoSignalOnce types and sends a message, streams the reply, and allows the tool call it asks
// for: the chat reads no signal outside a binding, writes none while its view is made, and leaves no effect that never
// runs again.
func TestATypicalChatSessionReadsNoSignalOnce(t *testing.T) {
	o := &streamingOwner{r: newRig(t, nil)}
	x := NewExtensionChat(func(text func() string, _ func() bool) { ui.Text(text) }, func() time.Time { return goldenNow })
	x.SpecFrom(o.spec)
	o.r.open(x.View())
	tester := ui.NewTester(o.r.palette.View, goldenWidth, goldenHeight)
	tester.Frame()
	tester.Type("build a toggle")
	tester.Key(0, ui.KeyEnter)
	o.r.palette.Redraw()
	tester.Frame()
	if len(o.messages) != 2 || x.draft.Peek() != "" {
		t.Fatalf("Enter sent %d messages and left the draft %q", len(o.messages), x.draft.Peek())
	}
	for _, part := range []string{"I’ll", " write", " the toggle."} {
		o.change(tester, func(reply *chat.Message) { reply.Text += part })
	}
	if !tester.HasText("I’ll write the toggle.") {
		t.Fatalf("the streamed reply shows %q", tester.Texts())
	}
	o.change(tester, func(reply *chat.Message) { reply.Status = chat.StatusComplete })
	o.messages = append(o.messages, chat.Message{Author: chat.AuthorTool, Status: chat.StatusRunning,
		Tool: &chat.ToolRun{CallID: "c1", Name: "write_extension", Label: "write_extension", Input: "toggle.js"}})
	o.change(tester, func(call *chat.Message) { call.Status, call.Tool.ApprovalToken = chat.StatusAwaiting, "q1" })
	tester.Key(palette.Mod, ui.KeyEnter)
	if !slices.Equal(o.allowed, []string{"q1"}) {
		t.Fatalf("⌘Enter allowed %q; want q1", o.allowed)
	}
	if u := tester.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside a binding: %v", u)
	}
	if w := tester.OwnedWrites(); len(w) > 0 {
		t.Errorf("signals written while the view was made: %v", w)
	}
	if e := tester.StaticEffects(); len(e) > 0 {
		t.Errorf("effects that read no signal: %v", e)
	}
}
