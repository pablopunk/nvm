package aichat

import (
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/search"
)

// compactRequestRunes is how much of a waiting call's request the activity row shows before it points to the full view.
const compactRequestRunes = 120

// requestReader is the whole request of the call that waits for the user's answer, with the words that title it.
type requestReader struct {
	title, text string
}

// waitingRequest is the reader of the tool call that waits for the user's answer and carries a request, or false.
func (x *ExtensionChat) waitingRequest() (requestReader, bool) {
	if x.presentation.activity < 0 {
		return requestReader{}, false
	}
	m := x.spec.Messages[x.presentation.activity]
	if m.Status != chat.StatusAwaiting || m.Tool == nil || m.Tool.Input == "" {
		return requestReader{}, false
	}
	return requestReader{title: humanToolLabel(m.Tool.Label, m.Tool.Name), text: m.Tool.Input}, true
}

// showFullRequestAction opens the whole request of the waiting call, such as a long address or multiline text, so the
// user reads all of it before they allow it.
func (x *ExtensionChat) showFullRequestAction() *search.Action {
	reader, ok := x.waitingRequest()
	if !ok {
		return nil
	}
	return &search.Action{Title: "Show Full Request", Label: palette.KeyLabel("⌃I"), Key: ui.KeyI, Mods: palette.Mod,
		Dismiss: search.DismissNever, Run: func(h search.Host) { h.Push(reader.view()) }}
}

// view is a read-only editor holding the whole request, as the palette shows long text.
func (r requestReader) view() *palette.View {
	text := r.text
	return &palette.View{Title: r.title, HideInput: true, Body: func(c *ui.Context, _ search.Host) {
		ui.TextArea(c, &text).Grow(1).Margin(12).Padding(10).FontSize(13).ReadOnly(true).AutoFocus().Value(r.text)
	}}
}

// compactRequest is the request on the activity row: its lines joined with a return symbol, so a line break cannot push
// the rest out of sight, and cut at compactRequestRunes. It reports whether anything was left out.
func compactRequest(request string) (string, bool) {
	joined := strings.ReplaceAll(request, "\n", " ⏎ ")
	if utf8.RuneCountInString(joined) <= compactRequestRunes {
		return joined, false
	}
	return string([]rune(joined)[:compactRequestRunes]) + "…", true
}

// fullRequestHint tells the user how to read a request the activity row cut.
func fullRequestHint() string {
	return "Part of it is hidden. " + palette.KeyLabel("⌃I") + " shows all of it before you answer."
}
