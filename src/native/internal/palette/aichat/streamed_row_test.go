package aichat

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
)

// TestAStreamedReplyKeepsItsViewWhileTokensArrive streams reasoning and then text into a reply, and ends it: the reply's
// Markdown is made once and follows the text to its end, so the view and how much of it the reveal shows never start
// over at a token, nor pop in when the reply ends. The reasoning shows in the status line while it streams, never in the
// conversation.
func TestAStreamedReplyKeepsItsViewWhileTokensArrive(t *testing.T) {
	o := &streamingOwner{r: newRig(t, nil)}
	made := 0
	x := NewExtensionChat(func(text func() string, _ func() bool) {
		made++
		ui.Text(text)
	}, func() time.Time { return goldenNow })
	x.SpecFrom(o.spec)
	o.r.open(x.View())
	tester := ui.NewTester(o.r.palette.View, goldenWidth, goldenHeight)
	tester.Frame()
	tester.Type("explain")
	tester.Key(0, ui.KeyEnter)
	o.r.palette.Redraw()
	tester.Frame()
	for _, part := range []string{"Weighing", " the", " options."} {
		o.change(tester, func(reply *chat.Message) { reply.Reasoning += part })
	}
	if !tester.HasText("Thinking") || !tester.HasText("Weighing the options.") {
		t.Fatalf("the status line shows %q; want Thinking and the newest reasoning", tester.Texts())
	}
	for _, part := range []string{"First", " paragraph.\n\n", "Second", " paragraph."} {
		o.change(tester, func(reply *chat.Message) { reply.Text += part })
	}
	if !tester.HasText("First paragraph.\n\nSecond paragraph.") {
		t.Fatalf("the streamed reply shows %q", tester.Texts())
	}
	o.change(tester, func(reply *chat.Message) { reply.Status = chat.StatusComplete })
	tester.Advance(300 * time.Millisecond)
	if made != 1 {
		t.Fatalf("the streamed reply's Markdown was made %d times; want once for the whole stream and its end", made)
	}
	if tester.HasText("Weighing the options.") || tester.HasText("Thinking") {
		t.Fatalf("the finished turn still shows its reasoning: %q", tester.Texts())
	}
}
