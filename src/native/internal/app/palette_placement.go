package app

// placedWindow is a window the palette places on the work area, which tells when it shows.
type placedWindow interface {
	OnShow(fn func()) (off func())
	Size() (width, height int)
	SetPosition(x, y int)
}

// placeAgainAsItShows places the window again once it shows, where place puts a window of its size; a nil place
// leaves it where the system puts it. MyGo's GTK 4 backend loses the X11 position hint as a hidden window maps again,
// so the window manager places it by its own policy while MyGo keeps reporting the position asked for; a move of the
// shown window is one the window manager honors.
func placeAgainAsItShows(w placedWindow, place func(w, h int) (int, int)) {
	if place == nil {
		return
	}
	w.OnShow(func() {
		w.SetPosition(place(w.Size()))
	})
}
