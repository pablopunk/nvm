package palette

import "github.com/egoist/mygo/ui"

// queryState owns the search field. Its text lives in the buffer the field edits, so the palette and the field never
// hold two copies, and only two things change it: the host, through setByHost, and the human's commits in the field.
// The buffer's version tells them apart: every write advances it, and setByHost notes the version it wrote.
type queryState struct {
	buffer      ui.TextBuffer
	hostVersion uint64
	typedByUser bool
}

// text is the field's text as it stands now, with every committed keystroke in it.
func (q *queryState) text() string { return q.buffer.String() }

// setByHost replaces the field's text at once, as a prefill, a recalled query, a clear, a reopen or navigation does. The
// field edits the new text with the next key, even one already queued. typed is the provenance the text keeps: false,
// or a restored draft's own.
func (q *queryState) setByHost(text string, typed bool) {
	q.buffer.Set(text)
	q.hostVersion = q.buffer.Version()
	q.typedByUser = typed
}

// noteHostWrite records a write the palette made through the field itself, such as a key handler's SetText.
func (q *queryState) noteHostWrite() { q.hostVersion = q.buffer.Version() }

// commitFieldText takes text the human typed that the field holds ahead of the buffer, as Enter finds it: it is theirs.
func (q *queryState) commitFieldText(text string) {
	q.buffer.Set(text)
	q.typedByUser = true
}

// editByUser records a commit the human made in the field, an edit that empties it included.
func (q *queryState) editByUser() { q.typedByUser = true }

// typed reports whether the human edited the field since the host last set it: a commit the field reported, or one
// already in the buffer that no frame has reported yet.
func (q *queryState) typed() bool {
	return q.typedByUser || q.buffer.Version() != q.hostVersion
}
