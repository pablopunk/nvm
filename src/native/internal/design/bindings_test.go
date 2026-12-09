package design

import (
	"bytes"
	"testing"

	"github.com/egoist/mygo/ui"
)

// frameOf renders view once in the given appearance and returns its pixels.
func frameOf(view func(), dark bool) []byte {
	tt := ui.NewTesterWith(view, 480, 120, ui.TesterOptions{Dark: dark})
	tt.Frame()
	return tt.Image().Pix
}

var bindingRow = RowData{Title: "Clipboard History", Subtitle: "Browse and paste what you copied", Tile: TileData{Glyph: "CB"}, Tone: "blue"}

// TestComponentsFollowTheThemeWithoutBeingMadeAgain makes a row in the light appearance, switches the window to dark,
// and checks it then draws as a row made in dark: the tokens follow the theme as they paint.
func TestComponentsFollowTheThemeWithoutBeingMadeAgain(t *testing.T) {
	made := 0
	view := func() {
		made++
		Row(bindingRow)
	}
	tt := ui.NewTester(view, 480, 120)
	tt.Frame()
	tt.SetDark(true)
	tt.Frame()
	if made != 1 {
		t.Fatalf("the row was made %d times, want once", made)
	}
	if !bytes.Equal(tt.Image().Pix, frameOf(func() { Row(bindingRow) }, true)) {
		t.Fatal("after the switch to dark the row does not draw as a row made in dark")
	}
}

// TestRowSelectionFollowsIsSelected moves the selection onto a row through IsSelected and checks it then draws as a
// row made selected, without being made again.
func TestRowSelectionFollowsIsSelected(t *testing.T) {
	selected := ui.NewSignal(false)
	bound := bindingRow
	bound.IsSelected = selected.Get
	tt := ui.NewTester(func() { Row(bound) }, 480, 120)
	tt.Frame()
	if !bytes.Equal(tt.Image().Pix, frameOf(func() { Row(bindingRow) }, false)) {
		t.Fatal("an unselected bound row does not draw as a plain row")
	}
	selected.Set(true)
	tt.Frame()
	static := bindingRow
	static.Selected = true
	if !bytes.Equal(tt.Image().Pix, frameOf(func() { Row(static) }, false)) {
		t.Fatal("a bound row, once selected, does not draw as a row made selected")
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("untracked signal reads: %v", u)
	}
}

// TestGalleryReadsStateOnlyInBindings renders every component and checks that none reads a signal or a window value
// in its body, where it would be read once and never followed.
func TestGalleryReadsStateOnlyInBindings(t *testing.T) {
	tt := ui.NewTester(Gallery, GalleryWidth, GalleryHeight)
	tt.Frame()
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("untracked reads: %v", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Fatalf("effects that never run again: %v", e)
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Fatalf("writes outside handlers: %v", w)
	}
}
