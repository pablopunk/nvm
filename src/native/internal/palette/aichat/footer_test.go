package aichat

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/search"
)

func TestChatFooterStopCancelsTheReply(t *testing.T) {
	stopped := false
	x := NewExtensionChat(func(text func() string, _ func() bool) { ui.Text(text) }, func() time.Time { return goldenNow })
	x.SetSpec(ExtensionChatSpec{
		Title:      "Chat",
		Messages:   []chat.Message{{Author: chat.AuthorAssistant, Text: "Working", Status: chat.StatusStreaming}},
		Stop:       func(search.Host) { stopped = true },
		ChooseTier: func(search.Host, chat.Tier) {},
		Tier:       chat.TierFast,
	})
	r := newRig(t, nil)
	r.open(x.View())
	tester := ui.NewTester(r.palette.View, goldenWidth, goldenHeight)
	tester.Frame()
	count := 0
	for _, text := range tester.Texts() {
		if text == "Stop" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("got %d Stop controls, want one", count)
	}
	if err := tester.Click("Stop"); err != nil {
		t.Fatalf("click Stop: %v", err)
	}
	tester.Frame()
	if !stopped {
		t.Fatal("Stop did not cancel the reply")
	}
}

func TestChatInputClearsFloatingFooterAfterResize(t *testing.T) {
	x := NewExtensionChat(func(text func() string, _ func() bool) { ui.Text(text) }, func() time.Time { return goldenNow })
	x.SetSpec(ExtensionChatSpec{Title: "Chat", Attach: true, PickFiles: func(bool, func(chat.Attachments)) {}})
	x.draft.Set("a message, so the footer offers Send")
	r := newRig(t, nil)
	r.open(x.View())
	tester := ui.NewTester(r.palette.View, goldenWidth, goldenHeight)
	for _, height := range []int{goldenHeight, 250} {
		tester.Resize(goldenWidth, float32(height))
		tester.Frame()
		input, ok := tester.Find("Attach files")
		footer, footerOK := tester.Find("Send")
		if !ok || !footerOK || input.Y+input.H > footer.Y {
			t.Fatalf("composer control overlaps footer at height %d: input=%v found=%t footer=%v found=%t", height, input, ok, footer, footerOK)
		}
	}
}
