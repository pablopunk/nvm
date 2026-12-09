package aichat

import (
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/design"
)

// shownReasoningBytes bounds the reasoning text the block draws: its newest part, so a long thought stays cheap to draw.
const shownReasoningBytes = 4000

// reasoningBlock is the model's reasoning of entry index, a disclosure titled Thinking. It is closed until the user
// opens it, and while it is open it shows the newest part of the reasoning.
func reasoningBlock(p *page, index int, reasoning string) {
	k := design.Tokens()
	open := p.thinkingOpen[index]
	// TODO(mygo 1.0): ui.Collapsible takes a signal in 1.0, not a pointer: keep open in a *ui.Signal and pass it
	// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if ui.Collapsible("Thinking", &open, func() {
		// TODO(mygo 1.0): .TextColor(k.Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(reasoningTail(reasoning)).Style(s.FontSize(12), s.TextColor(k.Muted))
	}).Changed() {
		p.thinkingOpen[index] = open
	}
}

// reasoningTail is the newest part of reasoning, at most shownReasoningBytes, cut on a whole rune and marked when cut.
func reasoningTail(reasoning string) string {
	if len(reasoning) <= shownReasoningBytes {
		return reasoning
	}
	start := len(reasoning) - shownReasoningBytes
	for start < len(reasoning) && !utf8.RuneStart(reasoning[start]) {
		start++
	}
	return "…" + reasoning[start:]
}

// latestReasoning returns the index of the newest entry of the transcript that has reasoning, or -1.
func latestReasoning(messages []chat.Message) int {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Reasoning != "" {
			return i
		}
	}
	return -1
}
