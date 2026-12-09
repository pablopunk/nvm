package extview

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/design"
)

// livePreviewBody draws the raw Markdown source beside its rendered preview.
func (ed *editorState) livePreviewBody() {
	ui.Row().Style(s.Grow(1), s.Margin(12), s.Gap(12)).Children(func() {
		// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep ed.text in a *ui.Signal and pass it
		ui.TextArea(&ed.text).Placeholder(ed.placeholder).Style(s.Grow(1), s.Padding(10), s.FontSize(14)).ReadOnly(ed.readOnly).AutoFocus().Value(ed.text)
		ui.Column().Style(s.Grow(1), s.Padding(10)).Children(func() { drawMarkdown(ed.text, ed.sess.markdown) })
	})
}

// markdownBody draws the Markdown editor of the page and takes over the text a typing in it changed.
func (ed *editorState) markdownBody() {
	doc := ed.rich.Sync(ed.text)
	editor := design.MarkdownEditor(doc, ed.placeholder).Bind(&ed.focus).AutoFocus()
	if editor.Changed() {
		markdown := doc.Text().Markdown()
		ed.rich.Read(markdown)
		ed.text = markdown
	}
}
