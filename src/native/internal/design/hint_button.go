package design

import "github.com/egoist/mygo/ui"

// HintButton draws a key hint as a pill a click runs, as the footer draws its actions: the title, then the key cap.
func HintButton(c *ui.Context, hint KeyHint, action func()) {
	footerButton(c, &hint, action)
}
