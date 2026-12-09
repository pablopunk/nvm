package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/search"
)

// sourceTextPt is the size of the source text in the source pane.
const sourceTextPt = 12

// extensionSourceView shows an extension's source as one scrolling pane, with no rows to choose.
func extensionSourceView(title, source string) *palette.View {
	return &palette.View{
		Title: title + " source", HideInput: true,
		Body: func(_ search.Host) {
			t := design.Tokens()
			ui.ScrollView().Style(s.Grow(1), s.Padding(12)).Children(func() {
				// TODO(mygo 1.0): .TextColor(t.Primary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(source).Style(s.FontSize(sourceTextPt), s.TextColor(t.Primary))
			})
		},
	}
}
