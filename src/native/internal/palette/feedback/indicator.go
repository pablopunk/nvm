package feedback

import (
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/design"
)

// Panel heights: a title and one line of text, then one more line for every charsPerLine characters of the message,
// up to maxLines, so a long message wraps instead of being cut. A status mark takes width, so its text wraps sooner.
const (
	baseHeight         = 56
	lineHeight         = 18
	charsPerLine       = 44
	charsPerLineStatus = 40
	maxLines           = 3
)

// Height returns the panel height that fits message read as tone.
func Height(message string, tone Tone) int {
	perLine := charsPerLine
	if statusKind(tone) != "" {
		perLine = charsPerLineStatus
	}
	lines := (utf8.RuneCountInString(message) + perLine - 1) / perLine
	lines = min(max(lines, 1), maxLines)
	return baseHeight + (lines-1)*lineHeight
}

// statusKind is the status mark a tone shows: success and error have one, the default tone has none.
func statusKind(tone Tone) string {
	switch tone {
	case ToneSuccess:
		return "success"
	case ToneError:
		return "error"
	}
	return ""
}

// statusColor is the color of a tone's status mark.
func statusColor(k *design.TokenSet, tone Tone) s.Color {
	if tone == ToneError {
		return k.Danger
	}
	return k.Success
}

// Indicator draws the HUD's panel: the title small and muted, the message below it. A success or an error puts its
// status mark at the left of the text; the default tone draws the text alone.
func Indicator(title, message string, tone Tone) {
	c := ui.Current()
	k := design.Tokens()
	c.Root().Style(s.Background(s.Transparent))
	design.Pane(func() {
		ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Padding(10, 14), s.Gap(2)).Children(func() {
			glyph := design.StatusGlyph(statusKind(tone))
			if glyph == nil {
				indicatorText(k, title, message)
				return
			}
			ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Gap(10), s.Align(s.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(statusColor(k, tone)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(glyph).Style(s.FontSize(20), s.TextColor(statusColor(k, tone)))
				ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Gap(2)).Children(func() { indicatorText(k, title, message) })
			})
		})
	})
}

// indicatorText draws the title and the message of the panel.
func indicatorText(k *design.TokenSet, title, message string) {
	// TODO(mygo 1.0): .TextColor(k.Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(title).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(k.Muted), s.SingleLine(true)).ContentTransition(design.IndicatorContentTransition())
	// TODO(mygo 1.0): .TextColor(k.Strong) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(message).Style(s.FontSize(13), s.TextColor(k.Strong)).ContentTransition(design.IndicatorContentTransition())
}
