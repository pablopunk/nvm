//go:build rig

package rigtest

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

const (
	aiFileText       = "Buy milk\nCall Ada at 5\n"
	aiFileSaved      = "FILE-SAVED-MARK"
	aiFileTrashed    = "FILE-TRASHED-MARK"
	aiFileName       = "ai-test.txt"
	aiFileTrashTitle = "to the Trash"
	// fullRequestReader names the read-only editor Show Full Request opens.
	fullRequestReader = "Full request"
)

// TestJourneyAISavesANoteToAFileAndTrashesIt: the AI saves a note to ~/Documents/ai-test.txt. The question shows the
// full path and the whole text, Ctrl+Enter allows it, and the file then holds exactly that text. A second turn moves the
// file to the Trash, which asks with the exact path; the file leaves Documents and lands in the desktop's Trash.
func TestJourneyAISavesANoteToAFileAndTrashesIt(t *testing.T) {
	save := `ref, err := ctx.Desktop().Files().WriteText("~/Documents/` + aiFileName + `", ` + strconv.Quote(aiFileText) + `, false)
if err != nil { return nil, err }
return ref.Path, nil`
	trash := `return nil, ctx.Desktop().Files().Trash("~/Documents/` + aiFileName + `")`
	app, fake := launchSignedInWithScript(t, "", scriptOf(
		programTurn(t, "call_save_file", save, aiFileSaved),
		programTurn(t, "call_trash_file", trash, aiFileTrashed),
	))
	documents := filepath.Join(app.Home(), "Documents")
	must(t, os.MkdirAll(documents, 0o755))
	path := filepath.Join(documents, aiFileName)

	askFirstQuestion(t, app, "Save a note to ~/Documents/ai-test.txt: buy milk, call Ada at 5")
	waitForApproval(t, app, aiFileName+`"`)
	shoot(t, app, "ai-files-1-asks-with-path-and-text")
	must(t, app.Key("ctrl+i"))
	_, err := app.WaitFor(fullRequestReader, elementWait)
	must(t, err)
	shoot(t, app, "ai-files-1b-full-request")
	must(t, app.Key("Escape"))
	waitForApproval(t, app, aiFileName+`"`)
	allowApproval(t, app)
	waitForTurnEnd(t, app, aiFileSaved)
	modelReceived(t, fake, "created the file", "(the user allowed it)")
	data, err := os.ReadFile(path)
	must(t, err)
	if string(data) != aiFileText {
		t.Fatalf("the file holds %q, want %q", data, aiFileText)
	}
	shoot(t, app, "ai-files-2-saved")

	askFollowUp(t, app, "Now move that file to the Trash")
	waitForApproval(t, app, aiFileTrashTitle)
	shoot(t, app, "ai-files-3-trash-asks")
	allowApproval(t, app)
	waitForTurnEnd(t, app, aiFileTrashed)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("the file is still in Documents: %v", err)
	}
	if _, err := os.Stat(filepath.Join(app.Home(), ".local", "share", "Trash", "files", aiFileName)); err != nil {
		t.Fatalf("the file is not in the Trash: %v", err)
	}
	shoot(t, app, "ai-files-4-trashed")
}
