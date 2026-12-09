package palette

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/search"
)

func TestPreviewChangesKeepTheComposerMountedAndFocused(t *testing.T) {
	var input ui.Element
	var side *Side
	draft := ui.NewSignal("")
	view := &View{
		Title: "Chat", Input: &input,
		Body: func(_ search.Host) {
			ui.TextAreaBase(draft).Ref(&input)
		},
		Side: func() *Side { return side },
	}
	h := newSplitHarness(t, view)
	h.typeText("before")
	preview := NewSide(&View{Title: "Preview"})
	for _, step := range []struct {
		title string
		side  *Side
		text  string
	}{
		{"preview arrives", preview, " arrives"},
		{"preview hides", nil, " hides"},
		{"preview returns", preview, " returns"},
	} {
		t.Run(step.title, func(t *testing.T) {
			want := draft.Peek() + step.text
			side = step.side
			h.p.Redraw()
			h.frame()
			h.typeText(step.text)
			if draft.Peek() != want {
				t.Fatalf("composer draft = %q, want %q", draft.Peek(), want)
			}
		})
	}
}
