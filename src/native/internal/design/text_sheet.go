package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TextSheetData is one page of long text: the text, the hint of an empty one, the name assistive technology reads, and
// the note under the text, such as a draft's state. An empty note takes no room.
type TextSheetData struct {
	Text        *ui.Signal[string]
	Placeholder string
	Label       string
	ReadOnly    bool
	Note        func() string
}

// TextSheet draws long text the way the prompt composer draws its draft, grown to fill the page: a borderless text area
// on the lens card, inset from the pane as every control is, so the text lines up with the footer and with ReadingInset.
// Every page that edits or reads long text draws it, so none falls back to the stock text area and its focus ring.
func TextSheet(d TextSheetData) *ui.TextAreaElement {
	return textSheetOn(s.Margin(Inset), d)
}

// textSheetOn draws the sheet with the card placed by place: inset from the pane on a page of its own, flush in a
// form whose column already keeps the inset.
func textSheetOn(place s.Attr, d TextSheetData) *ui.TextAreaElement {
	var area *ui.TextAreaElement
	textSheetCard(place, func() {
		k := Tokens()
		area = ui.TextAreaBase(d.Text).Placeholder(d.Placeholder).ReadOnly(d.ReadOnly)
		area.Style(s.Grow(1), LensTextStyle(k)).Scrollbars(false)
		if d.Label != "" {
			area.Label(d.Label)
		}
		if d.Note != nil {
			TextSheetNote(d.Note)
		}
	})
	return area
}

// TextSheetCard is the lens card a TextSheet sits on, for a page that draws its own long-text editor in it, such as
// the Markdown editor.
func TextSheetCard(children func()) {
	textSheetCard(s.Margin(Inset), children)
}

func textSheetCard(place s.Attr, children func()) {
	card := ui.Column().Style(s.Grow(1), place, s.Radius(ControlRadius))
	Lens(card, Tokens()).Children(children)
}

// TextSheetNote is the quiet line at the foot of a text sheet, such as a draft's state; it takes no room while empty.
func TextSheetNote(note func() string) {
	k := Tokens()
	ui.Show(func() bool { return note() != "" }, func() {
		ui.Text(note).Style(s.FontSize(11), s.TextColor(k.Tertiary), s.MaxLines(2), s.Margin(0, ControlPad, Inset))
	})
}

// LensTextStyle is the text of an input on the lens: its size, ink and placeholder, inset as a control's text is.
func LensTextStyle(k *TokenSet) s.Attr {
	return s.Of(s.PlaceholderColor(k.Tertiary), s.FontSize(13), s.TextColor(k.Strong), s.Padding(Inset, ControlPad))
}
