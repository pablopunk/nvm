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

// statusColor is the color of a status mark of kind.
func statusColor(k *design.TokenSet, kind string) s.Color {
	if kind == "error" {
		return k.Danger
	}
	return k.Success
}

// Message is what the HUD shows: a title, the text below it, and the tone it reads as.
type Message struct {
	Title, Text string
	Tone        Tone
}

// Indicator draws the HUD's panel: the title small and muted, the message below it. A success or an error puts its
// status mark at the left of the text; the default tone draws the text alone. message is followed as a binding (give it
// a signal's Get): the text crossfades in place, and only a new status mark makes the panel's content anew.
func Indicator(message func() Message) {
	ui.Current().Root().Style(s.Background(s.Transparent))
	design.Pane(func() {
		ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Padding(10, 14), s.Gap(2)).Children(func() {
			ui.DynamicOn(func() string { return statusKind(message().Tone) }, func(kind string) { indicatorBody(kind, message) })
		})
	})
}

// indicatorBody draws the text, after the status mark of kind when it has one.
func indicatorBody(kind string, message func() Message) {
	glyph := design.StatusGlyph(kind)
	if glyph == nil {
		indicatorText(message)
		return
	}
	color := statusColor(design.Tokens(), kind)
	ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Icon(glyph).Style(s.FontSize(20), s.TextColor(color))
		ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Gap(2)).Children(func() { indicatorText(message) })
	})
}

// indicatorText draws the title and the message of the panel.
func indicatorText(message func() Message) {
	k := design.Tokens()
	title := func() string { return message().Title }
	text := func() string { return message().Text }
	ui.Text(title).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(k.Muted), s.SingleLine(true)).ContentTransition(design.IndicatorContentTransition())
	ui.Text(text).Style(s.FontSize(13), s.TextColor(k.Strong)).ContentTransition(design.IndicatorContentTransition())
}
