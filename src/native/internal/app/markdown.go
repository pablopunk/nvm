package app

import (
	"github.com/egoist/mygo/ui/markdown"
)

// replyMarkdown shows a chat reply as Markdown. A reply still arriving streams in, revealed at an even pace; a
// finished one is parsed once. options outlives the view, so links and code blocks stay configured.
// It lives here rather than in the design package, which may not import the Markdown renderer (layer rules).
func replyMarkdown(src func() string, streaming bool, options *markdown.Options) {
	if streaming {
		markdown.Stream(src, false, options)
		return
	}
	markdown.View(src, options)
}
