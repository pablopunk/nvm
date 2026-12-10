package design

// HintButton draws a key hint as a pill a click runs, as the footer draws its actions: the title, then the key cap.
func HintButton(hint KeyHint, action func()) {
	footerButton(&hint, action)
}
