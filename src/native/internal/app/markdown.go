package app

import (
	"github.com/egoist/mygo/ui/markdown"
)

// replyReveal paces a streamed reply word by word at an even speed without fading it in: faded words read as grey
// ghost text that flickers while a reply arrives.
var replyReveal = &markdown.Reveal{Unit: markdown.ByWord, Fade: -1}

// replyMarkdown shows a chat reply as Markdown. One view lives from the reply's first word to its end: when done turns
// true the words still waiting finish at the same pace instead of the reply swapping to a new view that pops them in.
// options outlives the view, so links and code blocks stay configured.
// It lives here rather than in the design package, which may not import the Markdown renderer (layer rules).
func replyMarkdown(src func() string, done func() bool, options *markdown.Options) {
	if options.Reveal == nil {
		options.Reveal = replyReveal
	}
	markdown.Stream(src, done, options)
}
