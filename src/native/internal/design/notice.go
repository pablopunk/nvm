package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// NoticeData is a banner between the search field and the results: what is wrong, and the one button that
	// fixes it. Alert marks a problem (the title takes the danger color) rather than a plain status.
)

type NoticeData struct {
	Icon        string
	Title       string
	Detail      string
	ActionLabel string
	Alert       bool
}

// Notice draws the banner and reports whether its button was pressed this frame.
func Notice(d NoticeData) bool {
	k := Tokens()
	var pressed bool
	ui.Row().Style(s.Padding(8, 14), s.Gap(10), s.Align(s.Center)).Children(func() {
		// TODO(mygo 1.0): .TextColor(k.Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(Icon(d.Icon)).Style(s.FontSize(14), s.TextColor(k.Muted))
		ui.Column().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			title := k.Strong
			if d.Alert {
				title = k.Danger
			}
			// TODO(mygo 1.0): .TextColor(title) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(d.Title).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(title), s.SingleLine(true))
			// TODO(mygo 1.0): .TextColor(k.Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(d.Detail).Style(s.FontSize(11), s.TextColor(k.Muted), s.SingleLine(true))
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		pressed = ui.Button(d.ActionLabel).Clicked()
	})
	return pressed
}
