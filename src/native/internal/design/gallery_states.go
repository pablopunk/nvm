package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// galleryStates shows the states a view can be in: empty, a form with a focused field and an error, a chat
	// bubble, and the pane itself.
)

func galleryStates() {
	Section("EmptyState: nothing to show, and how to fix it")
	ui.Column().Style(s.Height(120)).Children(func() {
		EmptyState(EmptyData{Title: "No clipboard items found.", Subtitle: "Copy text or images and they will appear here."})
	})
	Section("FormField: focused single line, and a multi-line editor")
	FormField(FieldData{Label: "Name", Placeholder: "Email signature", Value: &galleryState.single, Focus: true})
	ui.Column().Style(s.Height(110)).Children(func() {
		FormField(FieldData{Label: "Content", Placeholder: "Text to paste…", Value: &galleryState.multiline, Multiline: true})
	})
	Section("FormError: a save that did not go through")
	FormError("Name and content are required.")
	Section("UserBubble: a short message, and one that wraps")
	UserBubble("Summarize the release notes.")
	UserBubble("Summarize the release notes in three bullet points, and keep each one under a line so the bubble wraps across the width of the palette.")
	Section("Pane: the window pane holds its content, with a material or without one")
	ui.Column().Style(s.Height(90)).Children(func() {
		Pane(func() {
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(Tokens().Strong) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("Pane body").Style(s.FontSize(13), s.TextColor(Tokens().Strong))
			})
		})
	})
}
