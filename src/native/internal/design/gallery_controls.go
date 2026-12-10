package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// galleryControls shows the small controls: keys, chips, the search row, the action menu, a popover and the footer.
func galleryControls() {
	Section("Keycap")
	ui.Row().Style(s.Gap(6)).Children(func() {
		Keycap("↵")
		Keycap("⌃K")
		Keycap("⌃⌫")
	})
	Section("Chip")
	ui.Row().Style(s.Gap(6)).Children(func() {
		Chip(ChipData{Icon: "sparkles", Bold: "Tab", Text: "to ask AI"})
		Chip(ChipData{Text: "Plain chip"})
	})
	Section("Select: a popup button, current and disabled")
	ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
		Select(SelectData{Options: []string{"Fast", "Smart"}, Selected: 0})
		Select(SelectData{Options: []string{"Fast", "Smart"}, Selected: 1, IsDisabled: galleryAlways})
	})
	Section("SearchRow: typed, empty, and a fixed title with back")
	SearchRow(SearchData{Placeholder: "Search Clipboard History", Query: ui.NewSignal("clip"), ShowAIHint: galleryAlways})
	SearchRow(SearchData{Placeholder: "Watcha gonna do?", Query: ui.NewSignal("")})
	SearchRow(SearchData{HideInput: true, Title: "Clipboard History", OnBack: galleryNothing})
	Section("ActionMenu: a selected action, one with a key, one with the return glyph")
	ui.Column().Style(s.Height(200)).Children(func() {
		ActionMenu([]MenuRow{
			{Title: "Copy to Clipboard", Enter: true},
			{Title: "Paste", Key: "⌃↵", Selected: true},
			{Title: "Pin", Key: "⌃P"},
			{Title: "Delete", Key: "⌃⌫"},
		}, MenuActions{})
	})
	Section("Popover: a raised surface over the pane")
	ui.Column().Style(s.Height(120)).Children(func() {
		Popover(ActionPlacement, func() {
			ui.Text("A popover holds any rows the action menu does not.").Style(s.FontSize(12), s.SingleLine(true))
		})
	})
	Section("Footer: with actions, and with a hint")
	ui.Column().Style(s.Height(FooterClearance)).Children(func() {
		Footer(FooterData{Name: "Clipboard History", Primary: &KeyHint{Title: "Copy to Clipboard", Key: "↵"}, Secondary: &KeyHint{Title: "Actions", Key: "⌃K"}})
	})
	ui.Column().Style(s.Height(FooterClearance)).Children(func() {
		Footer(FooterData{Name: "Settings", Hint: "esc Back"})
	})
}

// galleryAlways and galleryNothing stand in for the caller's state and handlers: the gallery shows every state at once,
// and its controls do nothing.
func galleryAlways() bool { return true }
func galleryNothing()     {}
