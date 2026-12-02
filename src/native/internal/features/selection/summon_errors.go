package selection

import "errors"

// ErrNoRecordedSource is returned when the palette holds no text field to read the selection from: it was not opened
// over one, or the summon that held one ended.
//
//lint:ignore ST1005 user-facing copy, shown as written
var ErrNoRecordedSource = errors.New("Nevermind did not record a text field when the palette opened. Select the text, open the palette from that app and try again")

// ErrSummonChanged is returned when the question about a read outlived the summon it was asked in.
//
//lint:ignore ST1005 user-facing copy, shown as written
var ErrSummonChanged = errors.New("The palette closed or opened again after this question, so nothing was read. Ask again")

// ErrProtectedField is returned for a password or secure field, or one the system cannot classify.
//
//lint:ignore ST1005 user-facing copy, shown as written
var ErrProtectedField = errors.New("The text field is a password field, or Nevermind cannot tell what it is, so nothing was read")

// ErrHeldFieldGone is returned when the app or the text field the palette opened over no longer exists.
//
//lint:ignore ST1005 user-facing copy, shown as written
var ErrHeldFieldGone = errors.New("The app or text field the palette opened over is gone, so nothing was read")

// ErrSelectionDenied is returned when the system refused Nevermind access to the text field.
//
//lint:ignore ST1005 user-facing copy, shown as written
var ErrSelectionDenied = errors.New("Nevermind needs Accessibility access to read the selected text")
