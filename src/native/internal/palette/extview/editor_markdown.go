package extview

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/design"
)

// livePreviewBody draws the raw Markdown source on the text sheet beside its rendered preview, which follows the source
// as it is typed and lines up with it at ReadingInset.
func (ed *editorState) livePreviewBody() {
	ui.Row().Style(s.Grow(1)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Basis(0)).Children(func() {
			design.TextSheet(design.TextSheetData{Text: ed.text, Placeholder: ed.placeholder, ReadOnly: ed.readOnly, Note: ed.statusNow}).Ref(&ed.focus).AutoFocus()
		})
		ui.Column().Style(s.Grow(1), s.Basis(0), s.Padding(design.Inset+design.Inset, design.ReadingInset)).Children(func() {
			drawMarkdown(ed.text, ed.sess.markdown)
		})
	})
}

// markdownBody draws the Markdown editor of the page; a typing in it hands the text its Markdown.
func (ed *editorState) markdownBody() {
	doc := ed.rich.Sync(ed.text.Peek())
	design.MarkdownEditor(doc, ed.placeholder, ed.readTypedMarkdown).Ref(&ed.focus).AutoFocus()
}

// readTypedMarkdown takes over the text a typing in the Markdown editor changed.
func (ed *editorState) readTypedMarkdown() {
	markdown := ed.rich.Sync(ed.text.Peek()).Text().Markdown()
	ed.rich.Read(markdown)
	ed.text.Set(markdown)
}
