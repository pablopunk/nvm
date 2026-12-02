package screentext

import "errors"

// ErrNoRecordedApp is returned when the palette recorded no app to read: it was not opened over another app, or the
// summon that recorded one ended.
//
//lint:ignore ST1005 user-facing copy, shown as written
var ErrNoRecordedApp = errors.New("Nevermind did not record an app when the palette opened. Open the palette over the window and ask again")

// ErrBringWindowToFront is returned when the app's frontmost window is not one window Nevermind can name with
// certainty, such as a floating panel or a sheet, or the app shows no window.
//
//lint:ignore ST1005 user-facing copy, shown as written
var ErrBringWindowToFront = errors.New("Nevermind could not tell which window to read, so nothing was read. Bring the window to the front, open the palette over it again and ask again")

// ErrSummonChanged is returned when the question about a read outlived the summon it was asked in.
//
//lint:ignore ST1005 user-facing copy, shown as written
var ErrSummonChanged = errors.New("The palette closed or opened again after this question, so nothing was read. Ask again")

// ErrWindowGone is returned when the window the palette opened over closed, or another app owns it now.
//
//lint:ignore ST1005 user-facing copy, shown as written
var ErrWindowGone = errors.New("The window you were asked about closed or moved off screen, so nothing was read. Open the palette over the window again and ask again")

// ErrWindowChanged is returned when the window's title is no longer the one the user was asked about, before or just
// after the capture; the picture is discarded.
//
//lint:ignore ST1005 user-facing copy, shown as written
var ErrWindowChanged = errors.New("The window changed after you were asked, so nothing was read. Open the palette over the window again and ask again")

// ErrScreenDenied is returned when the system refused Nevermind the screen capture.
//
//lint:ignore ST1005 user-facing copy, shown as written
var ErrScreenDenied = errors.New("Nevermind needs Screen Recording access to read the text on screen")

// ErrScreenUnsupported is returned where this computer cannot capture one window or read its text.
//
//lint:ignore ST1005 user-facing copy, shown as written
var ErrScreenUnsupported = errors.New("This computer cannot read the text of one window")

// ErrScreenReadFailed is returned when the capture or the text recognition failed for another reason. It carries no
// detail, so nothing the window showed reaches a message.
//
//lint:ignore ST1005 user-facing copy, shown as written
var ErrScreenReadFailed = errors.New("Nevermind could not read the text of the window")
