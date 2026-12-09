package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// FieldData is one input of a form: its label, its text and the hint of an empty one. Focus gives the field
	// the keyboard focus when the form opens; a form focuses its first field.
)

type FieldData struct {
	Label       string
	Placeholder string
	Value       *string
	Multiline   bool
	Focus       bool
}

// FormField draws a labelled input: a bold label over a single-line field, or over a multi-line editor that
// takes the space left in its column.
func FormField(d FieldData) {
	k := Tokens()
	// TODO(mygo 1.0): .TextColor(k.Secondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(d.Label).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(k.Secondary))
	if d.Multiline {
		editor := ui.TextArea(d.Value).Placeholder(d.Placeholder).Style(s.Grow(1), s.FontSize(13))
		if d.Focus {
			editor.AutoFocus()
		}
		return
	}
	field := ui.TextInput(d.Value).Placeholder(d.Placeholder)
	if d.Focus {
		field.AutoFocus()
	}
}

// FormError shows why a form did not save, under its fields.
func FormError(text string) {
	k := Tokens()
	// TODO(mygo 1.0): .TextColor(k.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(text).Style(s.TextColor(k.Danger), s.FontSize(12))
}
