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
}

// text is the field's text as it stands now, with every committed keystroke in it.
func (q *queryState) text() string { return q.buffer.String() }

// setByHost puts text in the field as a prefill, a recalled query, a clear, a reopen or navigation does, with the caret
// at its end, at once: a key typed next, even one already queued, continues it. Text taints the field; an empty one
// leaves it clean.
func (q *queryState) setByHost(text string) { q.write(text, text != "") }

// restore puts a draft back with the taint it had, as ending a history walk does.
func (q *queryState) restore(text string, tainted bool) { q.write(text, tainted && text != "") }

func (q *queryState) write(text string, tainted bool) {
	end := utf8.RuneCountInString(text)
	q.buffer.SetSelecting(text, end, end)
	q.hostTainted = tainted
}

// noteFieldState clears the taint once the field is seen empty, whoever emptied it, and discards the field's undo
// history with it: an undo must not bring host text back as the human's. MyGo reports no buffer commit to hook, so the
// palette samples the field each frame; a clear and a retype between two frames stay tainted, which fails closed.
func (q *queryState) noteFieldState() {
	if q.hostTainted && q.buffer.Len() == 0 {
		q.buffer.SetSelecting("", 0, 0)
		q.hostTainted = false
	}
}

// typed reports whether the field holds text only the human put there: it has text, and no host text since it was
// last empty.
func (q *queryState) typed() bool {
	return !q.hostTainted && q.text() != ""
}
