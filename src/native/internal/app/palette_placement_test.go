package app

import "testing"

// showingWindow is a placedWindow whose show the test triggers.
type showingWindow struct {
	shown         []func()
	width, height int
	moves         [][2]int
}

func (w *showingWindow) OnShow(fn func()) func() { w.shown = append(w.shown, fn); return func() {} }
func (w *showingWindow) Size() (int, int)        { return w.width, w.height }
func (w *showingWindow) SetPosition(x, y int)    { w.moves = append(w.moves, [2]int{x, y}) }

func (w *showingWindow) show() {
	for _, fn := range w.shown {
		fn()
	}
}

// The palette is placed again as it shows, for its size then: a window manager that places a window mapped again by
// its own policy would otherwise keep it elsewhere than where the palette asked, and pointer input aimed at what MyGo
// reports would miss.
func TestThePaletteIsPlacedAgainAsItShows(t *testing.T) {
	w := &showingWindow{width: 720, height: 470}
	placeAgainAsItShows(w, func(width, height int) (int, int) { return (1280 - width) / 2, 27 + height/10 })
	if len(w.moves) != 0 {
		t.Fatalf("the palette moved before it showed: %v", w.moves)
	}
	w.show()
	if want := [2]int{280, 74}; len(w.moves) != 1 || w.moves[0] != want {
		t.Fatalf("showing placed the palette at %v; want once at %v", w.moves, want)
	}
}

// Where the session does not let clients place windows, showing moves nothing.
func TestThePaletteStaysWhereTheSystemPutsItWithoutPlacement(t *testing.T) {
	w := &showingWindow{width: 720, height: 470}
	placeAgainAsItShows(w, nil)
	w.show()
	if len(w.shown) != 0 || len(w.moves) != 0 {
		t.Fatalf("without placement the palette listened to %d shows and moved %v", len(w.shown), w.moves)
	}
}
