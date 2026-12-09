package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// SelectData is a popup button, drawn as a pill nested in a group: the title of the selected option, then up and down chevrons.
)

type SelectData struct {
	// Options are the titles, in order. Selected is the index of the current one, checked in the menu.
	Options  []string
	Selected int
	// Disabled grays the control out and opens no menu, as while a reply streams.
	Disabled bool
}

// Select draws a popup button. A press opens the platform's menu below it, as a select's does: the options in order,
// a check mark on the selected one. It returns the index of the option chosen in that menu this frame, or -1 when none
// was. Escape and a click elsewhere close the menu with no choice.
func Select(d SelectData) int {
	k := Tokens()
	color := k.Strong
	if d.Disabled {
		color = k.Faint
	}
	chosen := -1
	button := ui.ButtonBase().Style(s.Height(InnerHeight), s.Padding(0, 8, 0, 10), s.Radius(InnerRadius)).Disabled(d.Disabled)
	InnerPill(button, k)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if !d.Disabled && button.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(k.LensEdge)
	}
	button.Children(func() {
		ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(selectedTitle(d)).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(color), s.SingleLine(true))
			// TODO(mygo 1.0): .TextColor(k.Secondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(Icon("chevrons-up-down")).Style(s.FontSize(11), s.TextColor(k.Secondary))
		})
	})
	button.Menu(func(m *ui.Menu) {
		chosen = fillSelectMenu(d.Options, d.Selected, func(title string, checked bool) bool {
			// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
			return m.Item(title).Checked(checked).Chosen()
		})
	})
	return chosen
}

// selectedTitle is the title of the selected option, or "" when no option has that index.
func selectedTitle(d SelectData) string {
	if d.Selected < 0 || d.Selected >= len(d.Options) {
		return ""
	}
	return d.Options[d.Selected]
}

// fillSelectMenu adds one item per option through item, checking the selected one. It returns the index whose item
// reports the choice, or -1.
func fillSelectMenu(options []string, selected int, item func(title string, checked bool) bool) int {
	chosen := -1
	for i, title := range options {
		if item(title, i == selected) {
			chosen = i
		}
	}
	return chosen
}
