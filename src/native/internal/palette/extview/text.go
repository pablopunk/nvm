package extview

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/pablopunk/nvm/native/internal/design"
)

func drawMarkdown(src string, md *markdown.Options) {
	markdown.View(src, md)
}

func drawPlainText(text string) {
	t := design.Tokens()
	// TODO(mygo 1.0): .TextColor(t.Primary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(text).Style(s.FontSize(11), s.TextColor(t.Primary))
}
