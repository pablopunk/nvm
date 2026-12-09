package aichat

import (
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/search"
)

// compactRequestRunes is how much of a waiting call's request the activity row shows before it points to the full view.
const compactRequestRunes = 120

// errRequestNoLongerWaits is the toast of Show Full Request when the call it was opened for no longer waits.
const errRequestNoLongerWaits = "That tool call is no longer waiting."

// showFullRequestTitle names the action that opens the reader.
const showFullRequestTitle = "Show Full Request"

// requestReaderLabel names the reader's editor for assistive technology.
const requestReaderLabel = "Full request"

// requestReader is the whole request of the question that waits for the user's answer, with the words that title it.
// callID and token name that question, as the transcript row showed them.
type requestReader struct {
	callID, token, title, text string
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
	return requestReader{callID: m.Tool.CallID, token: m.Tool.ApprovalToken, title: humanToolLabel(m.Tool.Label, m.Tool.Name), text: m.Tool.Input}, true
}

// sameQuestion reports whether two readers are of one question: the same call under the same host-issued token.
func (r requestReader) sameQuestion(other requestReader) bool {
	return r.callID == other.callID && r.token == other.token
}

// showFullRequestAction opens the whole request of the waiting call, such as a long address or multiline text, so the
// user reads all of it before they allow it. It is bound to the question the transcript shows when the panel builds it.
func (x *ExtensionChat) showFullRequestAction() *search.Action {
	reader, ok := x.waitingRequest()
	if !ok {
		return nil
	}
	return &search.Action{Title: showFullRequestTitle, Label: palette.KeyLabel("⌃I"), Key: ui.KeyI, Mods: palette.Mod,
		Dismiss: search.DismissNever, Run: func(h search.Host) { x.openRequestReader(h, reader) }}
}

// openRequestReader pushes the reader of the question shown only while that same question still waits, in the
// transcript and in the chat store when the host has one, so the request the user reads is always the one their answer
// goes to.
func (x *ExtensionChat) openRequestReader(h search.Host, shown requestReader) {
	if x.specFrom != nil {
		x.SetSpec(x.specFrom())
	}
	current, ok := x.waitingRequest()
	if !ok || !current.sameQuestion(shown) || !x.storeStillWaitsOn(shown.token) {
		h.Toast(errRequestNoLongerWaits)
		return
	}
	x.readRequestToken = current.token
	h.Push(current.view())
}

// openWaitingRequest opens the whole request of the question that waits now.
func (x *ExtensionChat) openWaitingRequest(h search.Host) {
	if reader, ok := x.waitingRequest(); ok {
		x.openRequestReader(h, reader)
	}
}

// requestNeedsReading reports whether the waiting question's request is cut on its row and the user has not opened it
// whole yet. Until they do, the chat offers Show Full Request instead of Allow.
func (x *ExtensionChat) requestNeedsReading() bool {
	reader, ok := x.waitingRequest()
	if !ok {
		return false
	}
	_, cut := compactRequest(reader.text)
	return cut && x.readRequestToken != reader.token
}

// storeStillWaitsOn reports whether the chat store still waits on the question of token. A view whose host keeps no
// store has only its transcript to go by.
func (x *ExtensionChat) storeStillWaitsOn(token string) bool {
	return x.spec.QuestionWaits == nil || x.spec.QuestionWaits(token)
}

// view is a read-only editor holding the whole request, as the palette shows long text. The editor is the page's
// input, so the palette gives it the keyboard on open and back after Command-K closes.
func (r requestReader) view() *palette.View {
	text := r.text
	// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
	editor := new(ui.Handle)
	return &palette.View{Title: r.title, HideInput: true, Input: editor, Body: func(_ search.Host) {
		// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep text in a *ui.Signal and pass it
		// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
		ui.TextArea(&text).Bind(editor).Style(s.Grow(1), s.Margin(12), s.Padding(10), s.FontSize(13)).ReadOnly(true).Value(r.text).Label(requestReaderLabel)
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

// fullRequestHint tells the user how to read a request the activity row cut, and that Allow waits until they have.
func fullRequestHint(unread bool) string {
	if unread {
		return "Part of it is hidden. " + palette.KeyLabel("⌃I") + " shows all of it; Allow waits until you read it."
	}
	return "Part of it is hidden. " + palette.KeyLabel("⌃I") + " shows all of it again."
}
