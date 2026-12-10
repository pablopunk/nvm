package palette

import (
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

// queryState owns the search field. Its text lives in the buffer the field edits, so the palette and the field never
// hold two copies. Its provenance is a taint that can only fail closed: any text the host puts in, a prefill or a
// recalled query, taints the field, and only an empty field is clean again. A late or spurious edit event can never
// make host text the user's; at worst, text the user typed after editing a prefill counts as the host's.
type queryState struct {
	buffer      ui.TextBuffer
	hostTainted bool
	// input is the field that edits the buffer on the page on top, or nil before one is made.
	input *ui.TextInputElement
}

// text is the field's text as it stands now, with every committed keystroke in it.
func (q *queryState) text() string { return q.buffer.String() }

// setByHost puts text in the field as a prefill, a recalled query, a clear, a reopen or navigation does, with the caret
// at its end, at once: a key typed next, even one already queued, continues it. Text taints the field; an empty one
// leaves it clean.
func (q *queryState) setByHost(text string) { q.write(text, text != "") }

// restore puts a draft back with the taint it had, as ending a history walk does.
func (q *queryState) restore(text string, tainted bool) { q.write(text, tainted && text != "") }

// write makes text the field's, as the app's: the field's history of edits goes with the text it replaced.
func (q *queryState) write(text string, tainted bool) {
	q.buffer.Set(text)
	q.hostTainted = tainted
	q.caretToEnd()
}

// caretToEnd puts the field's caret after its last rune once the field has taken the buffer's text. A field made later
// over the buffer starts with its caret there.
func (q *queryState) caretToEnd() {
	if q.input == nil || !q.input.Valid() {
		return
	}
	ui.Flush()
	end := utf8.RuneCountInString(q.text())
	q.input.SetTextSelection(end, end)
}

// noteFieldState clears the taint once the field is seen empty, whoever emptied it, and discards the field's undo
// history with it: an undo must not bring host text back as the human's. The field reports each edit of the user's,
// and the palette looks at the field then.
func (q *queryState) noteFieldState() {
	if q.hostTainted && q.buffer.Len() == 0 {
		q.buffer.Set("")
		q.hostTainted = false
	}
}

// typed reports whether the field holds text only the human put there: it has text, and no host text since it was
// last empty.
func (q *queryState) typed() bool {
	return !q.hostTainted && q.text() != ""
}

// selection is the field's caret or selection in runes, or the end of the text when no field shows it.
func (q *queryState) selection() (start, end int) {
	if q.input == nil || !q.input.Valid() {
		n := utf8.RuneCountInString(q.text())
		return n, n
	}
	return q.input.TextSelection()
}
