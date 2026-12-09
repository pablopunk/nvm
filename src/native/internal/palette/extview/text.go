package extview

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/pablopunk/nvm/native/internal/design"
)

// drawMarkdown draws Markdown source, which follows src when it is a signal or a function.
func drawMarkdown[V ui.StringValue](src V, md *markdown.Options) {
	markdown.View(src, md)
}

func drawPlainText(text string) {
	t := design.Tokens()
	ui.Text(text).Style(s.FontSize(11), s.TextColor(t.Primary))
}
