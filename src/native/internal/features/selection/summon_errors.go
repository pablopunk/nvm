package selection

import "errors"

// ErrNoRecordedSource is returned when the palette did not record the app it opened over, or the summon that did ended.
//
//lint:ignore ST1005 user-facing copy, shown as written
var ErrNoRecordedSource = errors.New("Nevermind did not record the app the palette opened over. Select the text, open the palette from that app and try again")

// ErrSummonChanged is returned when the question about a read outlived the summon it was asked in.
//
//lint:ignore ST1005 user-facing copy, shown as written
var ErrSummonChanged = errors.New("The palette closed or opened again after this question, so nothing was read. Ask again")

// ErrSelectionDenied is returned when the system refused Nevermind access to the selection or the keyboard.
//
//lint:ignore ST1005 user-facing copy, shown as written
var ErrSelectionDenied = errors.New("Nevermind needs Accessibility access to read the selected text")

// ErrSourceNotInFront is returned when another app took the front before the selection could be read.
//
//lint:ignore ST1005 user-facing copy, shown as written
var ErrSourceNotInFront = errors.New("The app the palette opened over is no longer in front, so nothing was read")
