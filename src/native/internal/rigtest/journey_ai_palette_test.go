//go:build rig

package rigtest

import "testing"

const (
	aiPaletteOpened = "PALETTE-OPENED-MARK"
	// aiPaletteQuestion is the start of the question the host writes for opening Clipboard History, a view of Nevermind.
	aiPaletteQuestion = "Open “Clipboard History” ("
	// openClipboardHistoryFromThePalette is the index's own Palette example: search, then open the item it finds.
	openClipboardHistoryFromThePalette = `for _, item := range ctx.Palette().Search("clipboard history") {
	if item.Title == "Clipboard History" {
		return item.Title, ctx.Palette().Open(item.Ref)
	}
}
return "not in the palette", nil`
)

// TestJourneyAIOpensClipboardHistoryFromThePalette (PR 5b): the AI finds Clipboard History with Palette().Search and
// opens it with Palette().Open. The host asks with the question it writes from the catalog; once the user allows it,
// the palette shows Clipboard History above the chat, with the text the user copied, and Escape returns to the chat.
func TestJourneyAIOpensClipboardHistoryFromThePalette(t *testing.T) {
	copied := uniqueClipboardText("rig palette")
	app, fake := launchSignedInWithScript(t, "", scriptOf(
		programTurn(t, "call_open_clipboard_history", openClipboardHistoryFromThePalette, aiPaletteOpened),
	))
	must(t, app.ClipboardSet(copied))

	askFirstQuestion(t, app, "Open clipboard history")
	waitForApproval(t, app, aiPaletteQuestion)
	shoot(t, app, "ai-palette-1-asks")
	allowApproval(t, app)

	_, err := app.WaitFor("Search Clipboard History", programRunWait)
	must(t, err)
	waitForRow(t, app, copied, clipWait)
	shoot(t, app, "ai-palette-2-clipboard-history-open")
	waitForModelRequest(t, fake, aiPaletteOpened, "opened “Clipboard History” in the palette")

	must(t, app.Key("Escape"))
	waitForTurnEnd(t, app, aiPaletteOpened)
	shoot(t, app, "ai-palette-3-escape-returns-to-the-chat")
}
