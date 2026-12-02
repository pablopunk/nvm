package screentext

import "errors"

// ErrNoRecordedWindow is returned when the palette recorded no window to read: it was not opened over another app's
// window, or the summon that recorded one ended.
//
//lint:ignore ST1005 user-facing copy, shown as written
var ErrNoRecordedWindow = errors.New("Nevermind did not record a window when the palette opened. Open the palette over the window and try again")

// ErrSummonChanged is returned when the question about a read outlived the summon it was asked in.
//
//lint:ignore ST1005 user-facing copy, shown as written
var ErrSummonChanged = errors.New("The palette closed or opened again after this question, so nothing was read. Ask again")

// ErrWindowGone is returned when the window the palette opened over closed, or another app owns it now.
//
//lint:ignore ST1005 user-facing copy, shown as written
var ErrWindowGone = errors.New("The window the palette opened over is gone, so nothing was read")

// ErrWindowChanged is returned when the window's title is no longer the one the user was asked about.
//
//lint:ignore ST1005 user-facing copy, shown as written
var ErrWindowChanged = errors.New("The window shows another title than the one you were asked about, so nothing was read. Ask again")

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
