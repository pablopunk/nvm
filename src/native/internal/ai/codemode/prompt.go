package codemode

// Offers says which conversation tools outside programs this computer offers, so the capability index names only those.
type Offers struct {
	// SelectionRead is read_selection: the computer can read the selection of the app the palette opened over.
	SelectionRead bool
	// ScreenRead is read_screen: the computer can capture the window the palette opened over and read its text.
	ScreenRead bool
}

// readSelectionToolName is the conversation tool Offers.SelectionRead stands for.
const readSelectionToolName = "read_selection"

// readScreenToolName is the conversation tool Offers.ScreenRead stands for.
const readScreenToolName = "read_screen"
