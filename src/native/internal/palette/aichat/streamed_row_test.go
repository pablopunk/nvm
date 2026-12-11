package aichat

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
)

// TestAStreamedReplyKeepsItsViewWhileTokensArrive streams reasoning and then text into a reply: the reply's Markdown is
// made once and follows the text, so the view and how much of it the reveal shows never start over, blank, at a token.
func TestAStreamedReplyKeepsItsViewWhileTokensArrive(t *testing.T) {
	o := &streamingOwner{r: newRig(t, nil)}
	made := 0
	x := NewExtensionChat(func(text func() string, _ bool) {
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
	for _, part := range []string{"First", " paragraph.\n\n", "Second", " paragraph."} {
		o.change(tester, func(reply *chat.Message) { reply.Text += part })
	}
	if !tester.HasText("First paragraph.\n\nSecond paragraph.") {
		t.Fatalf("the streamed reply shows %q", tester.Texts())
	}
	if made != 1 {
		t.Fatalf("the streamed reply's Markdown was made %d times; want once for the whole stream", made)
	}
}
