package design

import (
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// SearchData is the field at the top of the palette: an icon, then either the view's title or a text input. The row
// never shows progress: anything that appears or disappears beside the input moves the text the user is typing, so
// loading is shown in the footer and in the rows.
type SearchData struct {
	// Title is shown in place of the input when HideInput is set.
	Title     string
	HideInput bool
	// Back makes the icon a button that goes back a level.
	Back bool
	// Placeholder, Query and Input are the input's hint, text and focus handle. Buffer, when set, is the text in place
	// of Query: the caller can replace it at once, and the input edits the new text with the next key.
	Placeholder string
	Query       *string
	Buffer      *ui.TextBuffer
	Input       *ui.Handle
	// AIHint shows the "Tab to ask AI" chip beside the input.
	AIHint bool
	// Concealed masks the text while a secret is typed; the query still holds the real text.
	Concealed bool
	// CaretAtEnd puts the caret after the last rune of Query in this frame, for a text the app just set.
	CaretAtEnd bool
	// OnKey sees the keys the input would take before it takes them, and reports whether it took one. Nil leaves
	// every key to the input.
	OnKey func(k ui.TextKey) bool
}

// SearchEvents reports what the user did in the search row this frame. The caller acts on them.
type SearchEvents struct {
	Back, Changed, Submitted bool
	// Selection is the start and end, in characters, of the input's selection as this frame built it; start <= end.
	Selection [2]int
	// Focused reports whether the input has the keyboard focus.
	Focused bool
}

// SearchRow draws the search field and reports its events. It draws no state of its own: the query and the
// focus live with the caller.
func SearchRow(d SearchData) SearchEvents {
	var events SearchEvents
	ui.Row().Style(s.Padding(14, 18), s.Gap(12), s.Align(s.Center)).Children(func() {
		k := Tokens()
		// TODO(mygo 1.0): .TextColor(k.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		bolt := ui.Icon(BrandBolt(21)).Style(s.FontSize(21), s.TextColor(k.Accent))
		if d.Back {
			bolt.Role(ui.RoleButton).Label("Back")
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			events.Back = bolt.Clicked()
		}
		if d.HideInput {
			// TODO(mygo 1.0): .TextColor(k.Strong) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(d.Title).Style(s.FontSize(21), s.TextColor(k.Strong), s.Grow(1), s.SingleLine(true))
			return
		}
		// TODO(mygo 1.0): searchInput no longer takes a context: give the key to the element it makes with .Key
		// TODO(mygo 1.0): .TextColor(k.Strong) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .PlaceholderColor(k.Faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PlaceholderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
		in := searchInput(d).Bind(d.Input).Style(s.Grow(1), s.FontSize(21), s.TextColor(k.Strong), s.PlaceholderColor(k.Faint)).Placeholder(d.Placeholder).Label("Search")
		if d.Concealed {
			in = in.Password()
		}
		if d.CaretAtEnd {
			end := searchTextLength(d)
			in = in.SetTextSelection(end, end)
		}
		if d.OnKey != nil {
			in = in.OnTextKey(d.OnKey)
		}
		// TODO(mygo 1.0): .TextAnchorCaret is not in 1.0: see docs/ui/migration.md
		anchor, caret := in.TextAnchorCaret()
		events.Selection = [2]int{min(anchor, caret), max(anchor, caret)}
		events.Focused = in.Focused()
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		events.Changed = in.Changed()
		// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
		events.Submitted = in.Submitted()
		if d.AIHint {
			Chip(ChipData{Icon: "sparkles", Bold: "Tab", Text: "to ask AI"})
		}
	})
	return events
}

// searchInput is the field's input over the caller's buffer, or over its string.
func searchInput(d SearchData) ui.Element {
	if d.Buffer != nil {
		return ui.TextInputBufferBase(d.Buffer)
	}
	return ui.TextInputBase(d.Query)
}

// searchTextLength is the field's text length in runes.
func searchTextLength(d SearchData) int {
	if d.Buffer != nil {
		return d.Buffer.Len()
	}
	return utf8.RuneCountInString(*d.Query)
}
