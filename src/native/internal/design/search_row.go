package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// SearchData is the field at the top of the palette: an icon, then either the view's title or a text input. The row
// never shows progress: anything that appears or disappears beside the input moves the text the user is typing, so
// loading is shown in the footer and in the rows.
type SearchData struct {
	// Title is shown in place of the input when HideInput is set.
	Title     string
	HideInput bool
	// OnBack, when set, makes the icon a button that goes back a level.
	OnBack func()
	// Placeholder and Query are the input's hint and text. Buffer, when set, is the text in place of Query: the caller
	// can replace it at once, and the input edits the new text with the next key. PlaceholderNow, when set, is the hint
	// as it changes, such as the name of the form field being typed, and replaces Placeholder.
	Placeholder    string
	PlaceholderNow func() string
	Query          *ui.Signal[string]
	Buffer         *ui.TextBuffer
	// Input, when set, receives the input, for the caller to focus it, read its selection (TextSelection) and its
	// focus (Focused), or set its text and caret (ReplaceText, SetTextSelection).
	Input **ui.TextInputElement
	// ShowAIHint reports whether the "Tab to ask AI" chip shows beside the input. Nil never shows it.
	ShowAIHint func() bool
	// Concealed masks the text while a secret is typed; the query still holds the real text. IsConcealed, when set,
	// replaces it, for a field that starts and stops taking a secret while it is shown.
	Concealed   bool
	IsConcealed func() bool
	// OnKey sees the keys the input would take before it takes them, and reports whether it took one. Nil leaves
	// every key to the input.
	OnKey func(k ui.TextKey) bool
	// OnChange runs after the user edits the text, OnSubmit when Enter is pressed in the input.
	OnChange func()
	OnSubmit func()
}

// SearchRow draws the search field. It draws no state of its own: the query and the focus live with the caller, and
// what the user does reaches it through the handlers of d.
func SearchRow(d SearchData) {
	k := Tokens()
	ui.Row().Style(s.Padding(14, 18), s.Gap(12), s.Align(s.Center), s.Shadow(s.BoxShadow{Y: -1, Inset: true, Color: k.Hairline})).Children(func() {
		bolt := ui.Icon(BrandBolt(21)).Style(s.FontSize(21), s.TextColor(k.Accent))
		if d.OnBack != nil {
			bolt.Role(ui.RoleButton).Label("Back").OnClick(d.OnBack)
		}
		if d.HideInput {
			ui.Text(d.Title).Style(s.FontSize(21), s.TextColor(k.Strong), s.Grow(1), s.SingleLine(true))
			return
		}
		searchInput(d).Style(s.Grow(1), s.FontSize(21), s.TextColor(k.Strong), s.PlaceholderColor(k.Faint)).Label("Search")
		if d.ShowAIHint != nil {
			ui.Show(d.ShowAIHint, func() {
				Chip(ChipData{Icon: "sparkles", Bold: "Tab", Text: "to ask AI"})
			})
		}
	})
}

// searchInput is the field's input over the caller's buffer, or over its string, with the handlers of d.
func searchInput(d SearchData) *ui.TextInputElement {
	in := searchInputBase(d)
	if d.PlaceholderNow != nil {
		in = in.Placeholder(d.PlaceholderNow)
	} else {
		in = in.Placeholder(d.Placeholder)
	}
	if d.IsConcealed != nil {
		in = in.Password(d.IsConcealed)
	} else {
		in = in.Password(d.Concealed)
	}
	if d.OnKey != nil {
		in = in.OnTextKey(d.OnKey)
	}
	if d.OnChange != nil {
		in = in.OnChange(d.OnChange)
	}
	if d.OnSubmit != nil {
		in = in.OnSubmit(d.OnSubmit)
	}
	if d.Input != nil {
		*d.Input = in
	}
	return in
}

func searchInputBase(d SearchData) *ui.TextInputElement {
	if d.Buffer != nil {
		return ui.TextInputBufferBase(d.Buffer)
	}
	return ui.TextInputBase(d.Query)
}
