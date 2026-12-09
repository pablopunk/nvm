package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// SelectData is a popup button, drawn as a pill nested in a group: the title of the selected option, then up and down
// chevrons.
type SelectData struct {
	// Options are the titles, in order. Selected is the index of the current one, checked in the menu.
	Options  []string
	Selected int
	// IsDisabled reports whether the control is grayed out and opens no menu, as while a reply streams. Nil keeps it
	// enabled.
	IsDisabled func() bool
	// OnChoose runs with the index of the option chosen in the menu. Escape and a click elsewhere close the menu with
	// no choice.
	OnChoose func(option int)
}

// Select draws a popup button. A press opens the platform's menu below it, as a select's does: the options in order,
// a check mark on the selected one.
func Select(d SelectData) {
	k := Tokens()
	button := ui.ButtonBase().Style(s.Height(InnerHeight), s.Padding(0, 8, 0, 10), s.Radius(InnerRadius))
	if d.IsDisabled != nil {
		button = button.Disabled(d.IsDisabled)
	}
	InnerPill(button, k).Style(s.Hover(s.Background(k.LensEdge)), s.Disabled(s.Background(k.Fill)))
	button.Children(func() {
		ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
			ui.Text(selectedTitle(d)).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(k.Strong), s.SingleLine(true), s.Disabled(s.TextColor(k.Faint)))
			ui.Icon(Icon("chevrons-up-down")).Style(s.FontSize(11), s.TextColor(k.Secondary))
		})
	})
	button.Menu(func(m *ui.Menu) {
		fillSelectMenu(d.Options, d.Selected, func(title string, checked bool, choose func()) {
			m.Item(title).Checked(checked).OnClick(choose)
		}, d.OnChoose)
	})
}

// selectedTitle is the title of the selected option, or "" when no option has that index.
func selectedTitle(d SelectData) string {
	if d.Selected < 0 || d.Selected >= len(d.Options) {
		return ""
	}
	return d.Options[d.Selected]
}

// fillSelectMenu adds one item per option through item, checking the selected one. Choosing an item runs onChoose with
// its index.
func fillSelectMenu(options []string, selected int, item func(title string, checked bool, choose func()), onChoose func(int)) {
	for i, title := range options {
		item(title, i == selected, func() {
			if onChoose != nil {
				onChoose(i)
			}
		})
	}
}
