package golden

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// demoGroup is the directory of the demo goldens, committed under testdata/golden/design-golden/.
const demoGroup = "design-golden"

// demoCard is the harness's demo view: a title, a line of body text and an accent box, in the theme's
// colors so that the dark render differs from the light one. It reads no clock and no randomness, so its
// frame is the same on every run.
func demoCard() {
	ui.Column().Style(s.Padding(16), s.Gap(12), s.Background(s.Palette.Background)).Children(func() {
		ui.Text("Golden demo").Style(s.FontSize(13), s.TextColor(s.Palette.Text))
		ui.Text("Deterministic text on paper").Style(s.TextColor(s.Palette.TextMuted))
		ui.Box().Style(s.Width(120), s.Height(48), s.Radius(8), s.Background(s.Palette.Accent))
	})
}

var demoOptions = Options{Group: demoGroup, Width: 240, Height: 140}

// TestDemoCardMatrix compares the demo card in light and dark at 1x and 2x with the default tolerance.
func TestDemoCardMatrix(t *testing.T) {
	AssertMatrix(t, "card", demoCard, demoOptions)
}

// TestDemoCardIsPixelExact compares the light 1x demo card exactly. It is the test that fails on a
// one-pixel change; a default comparison would pass it, since one pixel is far below 0.1 percent.
func TestDemoCardIsPixelExact(t *testing.T) {
	strict := demoOptions
	strict.Strict = true
	Assert(t, "card", demoCard, strict)
}
