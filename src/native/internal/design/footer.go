package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// FooterClearance keeps fixed controls clear of the floating footer: a control and the inset on each side of it.
)

const FooterClearance = Inset + ControlHeight + Inset

// KeyHint is an action named with the key that runs it, as the footer shows it.
type KeyHint struct {
	Title string
	// Key is the key's label, already spelled for the platform. Empty draws the title alone.
	Key string
	// Emphasized makes the primary action stand out from secondary controls.
	Emphasized bool
	// Disabled keeps an unavailable action visible without accepting a click.
	Disabled bool
	// Identity, when set, keys the hint's button, so a press on the button of one identity never clicks the button of
	// another, such as the Allow of a later question drawn in the same place.
	Identity string
}

// FooterData is the status bar under the palette: where the user is, and what Enter and the action menu do.
type FooterData struct {
	Name          string
	HideName      bool
	Control       func()
	PrimaryAction func()
	// SecondaryAction runs on a click of the Secondary hint, which opens the action menu.
	SecondaryAction func()
	// Primary is what Enter does and Secondary what the action menu key opens. A page may have only one of them. With
	// neither, Hint, if set, is shown instead.
	Primary   *KeyHint
	Secondary *KeyHint
	Hint      string
}

// Footer draws the status bar of a view along the bottom edge of the pane: the context group on the left (where the user
// is and the view's value picker) and the actions group on the right (Actions, then the action Enter runs, last).
func Footer(d FooterData) {
	k := Tokens()
	ui.Row().Style(s.Position(s.Absolute), s.Bottom(Inset), s.Left(Inset), s.Right(Inset), s.Gap(Inset), s.Align(s.Center)).Children(func() {
		footerContext(k, d)
		ui.Box().Style(s.Grow(1))
		footerActions(d)
	})
}

// footerContext is the left group: the view's name and its control in one pill. It draws nothing when it has neither.
func footerContext(k *TokenSet, d FooterData) {
	showName := !d.HideName && d.Name != ""
	if !showName && d.Control == nil {
		return
	}
	footerGroup().Children(func() {
		if showName {
			ui.Row().Style(s.Height(InnerHeight), s.Gap(6), s.Padding(0, ControlPad-InnerInset), s.Align(s.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(k.Secondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(BrandBolt(13)).Style(s.FontSize(13), s.TextColor(k.Secondary))
				// TODO(mygo 1.0): .TextColor(k.Secondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(d.Name).Style(s.FontSize(12), s.TextColor(k.Secondary), s.SingleLine(true))
			})
		}
		if d.Control != nil {
			d.Control()
		}
	})
}

// footerActions is the right group: the secondary action, then the primary one last, where Enter's action belongs. With
// neither, the view's hint takes the group.
func footerActions(d FooterData) {
	if d.Primary == nil && d.Secondary == nil {
		if d.Hint != "" {
			k := Tokens()
			footerGroup().Children(func() {
				// TODO(mygo 1.0): .TextColor(k.Secondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(d.Hint).Style(s.FontSize(12), s.TextColor(k.Secondary), s.Padding(0, ControlPad-InnerInset), s.SingleLine(true))
			})
		}
		return
	}
	footerGroup().Children(func() {
		if d.Secondary != nil {
			footerButton(d.Secondary, d.SecondaryAction)
		}
		if d.Primary != nil {
			footerButton(d.Primary, d.PrimaryAction)
		}
	})
}

// footerGroup is one footer pill in the floating lens, which blurs the rows that scroll under it. Its edge is a border
// that takes layout space, so the padding gives it up and the nested pills sit one inner inset in from the curve.
func footerGroup() ui.Element {
	e := ui.Row().Style(s.Height(ControlHeight), s.Radius(ControlRadius), s.Padding(0, InnerInset-1), s.Gap(2), s.Align(s.Center))
	return FloatingLens(e, Tokens())
}

// footerButton draws a footer hint as a nested pill, title then key cap, that lights up under the pointer and runs
// action on a click. The emphasized hint wears gold glass. With no action it keeps the same shape without the hover.
// A click leaves the keyboard where it is: a hint is the pointer's way to a key of the field that types, and its button
// often goes away with the click, as Allow does once its question is answered.
func footerButton(hint *KeyHint, action func()) {
	k := Tokens()
	right := float32(10)
	if hint.Key != "" {
		right = InnerInset
	}
	button := ui.ButtonBase().Style(s.Height(InnerHeight), s.Radius(InnerRadius), s.Padding(0, right, 0, 10)).KeepFocus()
	if hint.Identity != "" {
		button = button.Key(hint.Identity)
	}
	if hint.Disabled {
		action = nil
		button.Disabled(true)
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := action != nil && button.Hovered()
	color := k.Strong
	if hint.Disabled {
		color = k.Secondary
	} else if hint.Emphasized {
		GoldGlass(button, k)
		color = k.GoldGlassText
		if hovered {
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			button.Border(1, k.Accent)
		}
	} else if hovered {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		button.Background(k.Fill)
	}
	button.Children(func() {
		ui.Row().Style(s.Height(InnerHeight), s.Gap(8), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(hint.Title).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(color), s.SingleLine(true))
			if hint.Key != "" {
				footerKeycap(hint.Key, color)
			}
		})
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if action != nil && button.Clicked() {
		action()
	}
}
