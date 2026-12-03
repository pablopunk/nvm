package design

import (
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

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
func SearchRow(c *ui.Context, d SearchData) SearchEvents {
	var events SearchEvents
	ui.Row(c).Padding(14, 18).Gap(12).AlignItems(ui.Center).Children(func() {
		k := Tokens(c)
		bolt := ui.Icon(c, BrandBolt(21)).FontSize(21).TextColor(k.Accent)
		if d.Back {
			bolt.Role(ui.RoleButton).Label("Back")
			events.Back = bolt.Clicked()
		}
		if d.HideInput {
			ui.Text(c, d.Title).FontSize(21).TextColor(k.Strong).Grow(1).SingleLine()
			return
		}
		in := searchInput(c.Key("search-input"), d).Bind(d.Input).Grow(1).FontSize(21).TextColor(k.Strong).
			Placeholder(d.Placeholder).PlaceholderColor(k.Faint).Label("Search")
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
		anchor, caret := in.TextAnchorCaret()
		events.Selection = [2]int{min(anchor, caret), max(anchor, caret)}
		events.Focused = in.Focused()
		events.Changed = in.Changed()
		events.Submitted = in.Submitted()
		if d.AIHint {
			Chip(c, ChipData{Icon: "sparkles", Bold: "Tab", Text: "to ask AI"})
		}
	})
	return events
}

// searchInput is the field's input over the caller's buffer, or over its string.
func searchInput(c *ui.Context, d SearchData) ui.Element {
	if d.Buffer != nil {
		return ui.TextInputBufferBase(c, d.Buffer)
	}
	return ui.TextInputBase(c, d.Query)
}

// searchTextLength is the field's text length in runes.
func searchTextLength(d SearchData) int {
	if d.Buffer != nil {
		return d.Buffer.Len()
	}
	return utf8.RuneCountInString(*d.Query)
}
