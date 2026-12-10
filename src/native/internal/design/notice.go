package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// NoticeData is a banner between the search field and the results: what is wrong, and the one button that
// fixes it. Alert marks a problem (the title takes the danger color) rather than a plain status.
type NoticeData struct {
	Icon        string
	Title       string
	Detail      string
	ActionLabel string
	Alert       bool
	// OnAction runs when the banner's button is pressed.
	OnAction func()
}

// Notice draws the banner.
func Notice(d NoticeData) {
	k := Tokens()
	ui.Row().Style(s.Padding(8, 14), s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Icon(Icon(d.Icon)).Style(s.FontSize(14), s.TextColor(k.Muted))
		ui.Column().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			title := k.Strong
			if d.Alert {
				title = k.Danger
			}
			ui.Text(d.Title).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(title), s.SingleLine(true))
			ui.Text(d.Detail).Style(s.FontSize(11), s.TextColor(k.Muted), s.SingleLine(true))
		})
		action := ui.Button(d.ActionLabel)
		if d.OnAction != nil {
			action.OnClick(d.OnAction)
		}
	})
}
