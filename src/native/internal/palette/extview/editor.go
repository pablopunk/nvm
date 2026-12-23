package extview

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/search"
)

// editorState is one editor page: its text, the draft it autosaves under when the view asks for one, and what its
// submit does with the text. The text is a signal the text area edits; status and draft are plain fields, and shown
// counts their changes for the status line.
type editorState struct {
	// livePreview shows the Markdown source beside its rendered preview.
	livePreview bool
	sess        *Session
	page        *palette.View
	text        *ui.Signal[string]
	countedText string
	placeholder string
	readOnly    bool
	status      string
	shown       *ui.Signal[uint64]
	submitFn    func(h search.Host, text string)
	draft       *draftTrack
	edits       uint64
	// markdown draws the text as a Markdown editor rather than a plain text area.
	markdown bool
	rich     design.MarkdownSource
	// focus is the text area or the Markdown editor, which the palette focuses because the page hides its search field.
	focus ui.Element
}

// draftTrack is the autosave state of one editor. Blocked means a stored draft from another version waits for the
// user's choice, so autosave must not overwrite it yet.
type draftTrack struct {
	options api.DraftOptions
	dirty   bool
	armed   bool
	blocked bool
}

// editorView builds the page of a ViewEditor. Its submit action gets the text as Invocation.EditorContent.
func (s *Session) editorView(spec api.EditorSpec) *palette.View {
	ed := newEditorState(s, s.view.Title, spec.Content, spec.Placeholder, spec.ReadOnly)
	ed.markdown = spec.Format == "markdown" && !spec.LivePreview
	ed.livePreview = spec.Format == "markdown" && spec.LivePreview
	if spec.TitleFromLine {
		fallback := s.view.Title
		ed.page.TitleFn = func() string { return titleFromFirstLine(ed.text.Get(), fallback) }
	}
	ed.submitFn = func(h search.Host, text string) { ed.submitTo(h, spec.Submit, text) }
	if spec.Draft != nil {
		ed.attachDraft(*spec.Draft)
	}
	return ed.page
}

// multilineEditor is the editor a multi-line form field opens. Save pops it and hands the text to done, which stores
// the value on the form page below.
func (s *Session) multilineEditor(field api.Field, text string, done func(h search.Host, text string)) *editorState {
	ed := newEditorState(s, fieldName(field), text, fieldPlaceholder(field), false)
	ed.submitFn = func(h search.Host, text string) {
		h.Pop()
		done(h, text)
	}
	return ed
}

func newEditorState(s *Session, title, text, placeholder string, readOnly bool) *editorState {
	ed := &editorState{sess: s, text: ui.NewSignal(text), countedText: text, placeholder: placeholder, readOnly: readOnly,
		shown: ui.NewSignal[uint64](0)}
	ed.page = &palette.View{
		Title: title, HideInput: true,
		OnKey:   ed.key,
		OnLeave: ed.leave,
		Body:    ed.body,
		// The text is the page's input, so the palette gives it the keyboard on open and back after Command-K closes.
		Input: &ed.focus,
	}
	if !readOnly {
		ed.page.Primary = ed.savePrimary
		ed.page.FooterPrimary = ed.save
	}
	return ed
}

// body draws the text on the page's text sheet, the prompt composer's card grown to fill the page, with the status
// line under the text. Every change of the text counts as an edit, however it reached the text area, the way the notes
// editor does.
func (ed *editorState) body(_ search.Host) {
	ui.Column().Style(style.Grow(1)).Children(func() {
		switch {
		case ed.markdown:
			design.TextSheetCard(func() {
				ui.Column().Style(style.Grow(1), style.Padding(design.Inset, design.ControlPad)).Children(ed.markdownBody)
				design.TextSheetNote(ed.statusNow)
			})
		case ed.livePreview:
			ed.livePreviewBody()
		default:
			design.TextSheet(design.TextSheetData{Text: ed.text, Placeholder: ed.placeholder, ReadOnly: ed.readOnly, Note: ed.statusNow}).Ref(&ed.focus).AutoFocus()
		}
		ui.Watch(ed.text.Get, func(string, string) { ed.noticeTextChange() })
	})
}

// noticeTextChange counts every change of the text as an edit, however the text area reports it.
func (ed *editorState) noticeTextChange() {
	if ed.text.Peek() == ed.countedText {
		return
	}
	ed.countedText = ed.text.Peek()
	ed.edited()
}

// setText replaces the text with one the program chose, such as a recovered draft. That is not an edit, so the next
// noticeTextChange does not count it.
func (ed *editorState) setText(text string) {
	ed.countedText = text
	ed.text.Set(text)
	if ed.markdown {
		ed.rich.Sync(text)
	}
}

// setStatus changes the status line's notice.
func (ed *editorState) setStatus(status string) {
	ed.status = status
	ed.touch()
}

// touch shows a change of the status or of the draft's dirty flag on the status line.
func (ed *editorState) touch() {
	ed.shown.Set(ed.shown.Peek() + 1)
}

// statusNow is the status line, followed in a binding: it changes with the status and the draft's state.
func (ed *editorState) statusNow() string {
	ed.shown.Get()
	return ed.statusLine()
}

func (ed *editorState) statusLine() string {
	if ed.status == "" && ed.draft != nil && ed.draft.dirty {
		return "Unsaved changes"
	}
	return ed.status
}

// key submits on Command-Enter. Escape is left to the palette, which goes back and saves a dirty draft on the way.
func (ed *editorState) key(h search.Host, k ui.KeyEvent) bool {
	if ed.readOnly || !pressed(k, palette.Mod, ui.KeyEnter) {
		return false
	}
	ed.submitFn(h, ed.text.Peek())
	return true
}

// savePrimary is the footer's Save, named with its Command-Enter, as the prompt composer names its Enter.
func (ed *editorState) savePrimary() *design.KeyHint {
	return &design.KeyHint{Title: saveTitle, Key: palette.KeyLabel("⌃↵")}
}

// save is a click on the footer's Save: the same submit as Command-Enter.
func (ed *editorState) save() {
	if h := ed.sess.host; h != nil {
		ed.submitFn(h, ed.text.Peek())
	}
}

// leave writes a pending draft before the page goes away, so leaving never loses typed text.
func (ed *editorState) leave() {
	ed.flush()
}

// submitTo runs the view's submit action with the text. A successful run clears the draft's dirty flag unless the
// text changed while the run was in flight; the extension is expected to commit its own draft.
func (ed *editorState) submitTo(h search.Host, action *api.Action, text string) {
	if action == nil || action.Ref == nil {
		h.Toast(unavailableMessage)
		return
	}
	edits := ed.edits
	ed.sess.submit(h, api.Invocation{Ref: *action.Ref, EditorContent: text}, func(failed bool) {
		if failed || ed.draft == nil || ed.edits != edits {
			return
		}
		ed.draft.dirty = false
		ed.touch()
	})
}

func (ed *editorState) edited() {
	ed.edits++
	if ed.draft != nil {
		ed.draft.dirty = true
		ed.armTimer()
	}
	ed.setStatus("")
}

// armTimer schedules one flush after the debounce. It never has two timers pending, and it stands still while blocked.
func (ed *editorState) armTimer() {
	track, clock := ed.draft, ed.sess.deps.Clock
	if track == nil || track.armed || track.blocked || clock == nil {
		return
	}
	track.armed = true
	timer := clock.After(durationMs(track.options.DebounceMs, int64(defaultDraftDebounce/time.Millisecond)))
	go func() {
		<-timer
		ed.sess.onUI(func() {
			track.armed = false
			ed.flush()
		})
	}()
}

// flush writes the text as the draft, if it has unsaved changes and nothing blocks the write. A failed write keeps the
// text dirty and retries on the next debounce.
func (ed *editorState) flush() {
	track, store := ed.draft, ed.sess.deps.Drafts
	if track == nil || !track.dirty || track.blocked || store == nil {
		return
	}
	edits := ed.edits
	args := protocol.DraftSaveArgs{Key: track.options.Key, Version: track.options.Version, Content: ed.text.Peek()}
	if err := store.SaveDraft(ed.sess.extID, args); err != nil {
		ed.setStatus("The draft could not be saved; retrying")
		ed.armTimer()
		return
	}
	// The store's write runs the UI loop, so a key can land during it; that edit stays dirty and keeps its timer.
	if ed.edits != edits {
		return
	}
	track.dirty = false
	ed.setStatus("Draft saved")
	ed.autosave()
}

// autosave runs the view's Autosave action with the text the draft now holds. The extension's own store takes the
// text there, so the draft stays an unsaved-work buffer. A failure shows on the status line.
func (ed *editorState) autosave() {
	track := ed.draft
	if track.options.Autosave == nil || track.options.Autosave.Ref == nil || ed.sess.deps.Invoke == nil {
		return
	}
	in := api.Invocation{Ref: *track.options.Autosave.Ref, EditorContent: ed.text.Peek(), Installation: ed.sess.installationIdentity}
	ed.sess.deps.Invoke(ed.sess.extID, in, func(result api.Result, failure *api.Failure) {
		if result.DataChanged && ed.sess.parent != nil {
			ed.sess.parent.refreshAfterMutation()
		}
		if failure != nil {
			ed.setStatus(failure.Message)
		}
	})
}

// attachDraft recovers the stored draft of the view. A draft of the same version is the text the user typed, so it
// comes back; one of another version is a conflict, which the extension resolves.
func (ed *editorState) attachDraft(options api.DraftOptions) {
	store := ed.sess.deps.Drafts
	if store == nil {
		return
	}
	ed.draft = &draftTrack{options: options}
	lookup, err := store.LoadDraft(ed.sess.extID, options.Key)
	switch {
	case err != nil:
		ed.draft.blocked = true
		ed.setStatus("The draft could not be read; it will not be overwritten")
	case !lookup.Found:
	case lookup.Draft.Version == options.Version:
		ed.setText(lookup.Draft.Content)
		ed.setStatus("Recovered unsaved text")
	default:
		ed.resolveConflict(lookup.Draft)
	}
}

// resolveConflict asks the extension's OnConflict handler what to do with a stored draft of another version. Without
// a handler the draft is kept as it is: autosave stays blocked, so nothing is overwritten silently.
func (ed *editorState) resolveConflict(stored protocol.DraftRecord) {
	track := ed.draft
	track.blocked = true
	if track.options.OnConflict == nil || ed.sess.deps.Invoke == nil {
		ed.setStatus("An unsaved draft from another version is kept until you choose")
		return
	}
	conflict := api.DraftConflict{
		Key: track.options.Key, StoredVersion: stored.Version, StoredContent: stored.Content,
		CurrentVersion: track.options.Version, CurrentContent: ed.text.Peek(),
	}
	in := api.Invocation{Ref: *track.options.OnConflict, DraftConflict: &conflict, Installation: ed.sess.installationIdentity}
	ed.sess.deps.Invoke(ed.sess.extID, in, func(result api.Result, failure *api.Failure) {
		ed.applyConflict(result, failure, stored)
	})
}

// applyConflict applies the resolution the handler chose: reset discards the stored draft and keeps the current text,
// restore-old shows the stored text, and migrate shows the handler's content. Each one lets autosave write again.
func (ed *editorState) applyConflict(result api.Result, failure *api.Failure, stored protocol.DraftRecord) {
	track, store := ed.draft, ed.sess.deps.Drafts
	if failure != nil {
		ed.setStatus(failure.Message)
		return
	}
	if result.Draft == nil {
		ed.setStatus("The draft conflict was not resolved")
		return
	}
	switch result.Draft.Resolution {
	case "reset":
		if err := store.DiscardDraft(ed.sess.extID, track.options.Key); err != nil {
			ed.setStatus("The stored draft could not be discarded")
			return
		}
	case "restore-old":
		ed.setText(stored.Content)
		track.dirty = true
	case "migrate":
		ed.setText(result.Draft.Content)
		track.dirty = true
	default:
		ed.setStatus("The draft conflict has an unknown resolution")
		return
	}
	track.blocked = false
	ed.setStatus("")
	ed.armTimer()
}

const saveTitle = "Save"

func saveHint() string {
	return palette.KeyLabel("⌃↵") + " " + saveTitle
}
