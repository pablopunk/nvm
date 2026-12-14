package design

import "github.com/egoist/mygo/ui"

// secondaryButton is the pointer button MyGo reports for a right-click.
const secondaryButton = 1

// OnSecondaryPress runs fn when el is pressed with the secondary button, as a right-click opens a row's action menu.
func OnSecondaryPress(el ui.Element, fn func()) ui.Element {
	return el.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == secondaryButton {
			fn()
		}
	})
}
