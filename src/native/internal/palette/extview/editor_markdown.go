package extview

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/design"
)

// livePreviewBody draws the raw Markdown source beside its rendered preview, which follows the source as it is typed.
func (ed *editorState) livePreviewBody() {
	ui.Row().Style(s.Grow(1), s.Margin(12), s.Gap(12)).Children(func() {
		ui.TextArea(ed.text).Placeholder(ed.placeholder).Style(s.Grow(1), s.Padding(10), s.FontSize(14)).ReadOnly(ed.readOnly).AutoFocus()
		ui.Column().Style(s.Grow(1), s.Padding(10)).Children(func() { drawMarkdown(ed.text, ed.sess.markdown) })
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
