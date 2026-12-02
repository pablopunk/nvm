package app

import (
	aichatsbuiltin "github.com/pablopunk/nvm/native/internal/ext/builtins/aichats"
	clipboardbuiltin "github.com/pablopunk/nvm/native/internal/ext/builtins/clipboard"
	dictbuiltin "github.com/pablopunk/nvm/native/internal/ext/builtins/dictation"
	notesbuiltin "github.com/pablopunk/nvm/native/internal/ext/builtins/notes"
	snippetsbuiltin "github.com/pablopunk/nvm/native/internal/ext/builtins/snippets"
	timersbuiltin "github.com/pablopunk/nvm/native/internal/ext/builtins/timers"
	"github.com/pablopunk/nvm/native/internal/shortcuts"
)

// navigationOnlyPaletteItems are the palette items, by stable identity, whose selection only shows a page of Nevermind.
// The built-in AI's open of one of them is a Write; every other item is External. An item joins this list only when
// selecting it runs nothing beyond showing its page.
var navigationOnlyPaletteItems = map[string]bool{
	"nevermind:" + shortcuts.CommandExtensions:                                    true,
	"nevermind:" + shortcuts.CommandKeyboardShortcuts:                             true,
	"nevermind:" + shortcuts.CommandBackgroundTasks:                               true,
	"nevermind:" + shortcuts.CommandSettings:                                      true,
	"nevermind:" + shortcuts.CommandShowRecentErrors:                              true,
	"nevermind:" + shortcuts.CommandOSPermissions:                                 true,
	extensionCommandIdentity(clipboardbuiltin.ID, clipboardbuiltin.ListCommandID): true,
	extensionCommandIdentity(snippetsbuiltin.ID, snippetsbuiltin.ListCommandID):   true,
	extensionCommandIdentity(dictbuiltin.ID, dictbuiltin.HistoryCommandID):        true,
	extensionCommandIdentity(aichatsbuiltin.ID, aichatsbuiltin.CommandAIChats):    true,
}

// paletteEffects are the consequences the host knows of selecting an item, in the words that follow its title in the
// user's question, such as "Cancel Timer cancels the running timer". A Nevermind command is keyed by its identity and
// title, since one id can name two commands, such as Log in and Log out.
var paletteEffects = map[string]string{
	"nevermind:" + shortcuts.CommandCheckForUpdates + "|" + checkForUpdatesTitle: "checks for a Nevermind update and downloads one it finds",
	"nevermind:" + shortcuts.CommandSignInOut + "|Log out of Nevermind":          "signs you out of your Nevermind account",
	"nevermind:" + shortcuts.CommandSignInOut + "|Log in to Nevermind":           "starts signing you in to your Nevermind account in the browser",
	extensionCommandIdentity(timersbuiltin.ID, timersbuiltin.CancelCommandID):    "cancels the running timer",
	extensionCommandIdentity(timersbuiltin.ID, timersbuiltin.StartCommandID):     "starts a timer",
	extensionCommandIdentity(notesbuiltin.ID, notesbuiltin.NewNoteCommandID):     "creates a note",
	extensionCommandIdentity(notesbuiltin.ID, notesbuiltin.NewWindowCommandID):   "creates a note in a new floating window",
	extensionCommandIdentity(notesbuiltin.ID, notesbuiltin.ToggleCommandID):      "shows or hides the floating notes window",
}
