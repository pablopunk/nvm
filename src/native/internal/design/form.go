package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// FieldData is one input of a form: its label, its text and the hint of an empty one. Focus gives the field
// the keyboard focus when the form opens; a form focuses its first field.
type FieldData struct {
	Label       string
	Placeholder string
	Value       *ui.Signal[string]
	Multiline   bool
	Focus       bool
	// Ref, when set, keeps the field's input, so a page can name it as the input its palette focuses.
	Ref *ui.Element
}

// FormField draws a labelled input: a bold label over a single-line field on the lens, or over a text sheet that
// takes the space left in its column, so a form's inputs look like the prompt composer's.
func FormField(d FieldData) {
	k := Tokens()
	ui.Text(d.Label).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(k.Secondary))
	if d.Multiline {
		editor := textSheetOn(s.Margin(0), TextSheetData{Text: d.Value, Placeholder: d.Placeholder, Label: d.Label})
		keepFieldRef(editor.Element, d.Ref)
		if d.Focus {
			editor.AutoFocus(focusInPlace)
		}
		return
	}
	card := ui.Column().Style(s.MinHeight(ControlHeight), s.Radius(ControlRadius), s.Justify(s.Center))
	Lens(card, k).Children(func() {
		field := ui.TextInputBase(d.Value).Placeholder(d.Placeholder)
		field.Style(LensTextStyle(k)).Label(d.Label)
		keepFieldRef(field.Element, d.Ref)
		if d.Focus {
			field.AutoFocus(focusInPlace)
		}
	})
}

func keepFieldRef(el ui.Element, ref *ui.Element) {
	if ref != nil {
		*ref = el
	}
}

// focusInPlace gives a field the focus where it shows, as the form opens, without scrolling the page to it.
var focusInPlace = ui.FocusOptions{PreventScroll: true}

// FormError shows why a form did not save, under its fields.
func FormError(text string) {
	k := Tokens()
	ui.Text(text).Style(s.TextColor(k.Danger), s.FontSize(12))
}
