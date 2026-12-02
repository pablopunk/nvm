package services

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/platform/real"
)

func identityOf(t *testing.T, path string) *platform.FileIdentity {
	t.Helper()
	identity, err := platform.ReadFileIdentity(real.NewPorts().FS, path)
	if err != nil {
		t.Fatal(err)
	}
	return &identity
}

// A move renames a file into a free path and never replaces one or creates a folder.
func TestMoveRenamesAFileAndNeverReplacesOne(t *testing.T) {
	home := t.TempDir()
	from, to, taken := filepath.Join(home, "a.txt"), filepath.Join(home, "b.txt"), filepath.Join(home, "c.txt")
	for path, text := range map[string]string{from: "a", taken: "c"} {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h := realFilesHandler(t, Deps{HostProgram: true, Home: home})
	mustOK(t, serveProgram(t, h, protocol.ServiceDesktopFiles, protocol.OpMove, protocol.MoveFileArgs{From: from, To: to}))
	if data, _ := os.ReadFile(to); string(data) != "a" {
		t.Fatalf("moved file holds %q", data)
	}
	requireCode(t, serveProgram(t, h, protocol.ServiceDesktopFiles, protocol.OpMove, protocol.MoveFileArgs{From: to, To: taken}), api.CodeInvalid, "never replaces")
	if data, _ := os.ReadFile(taken); string(data) != "c" {
		t.Fatalf("a move replaced a file: %q", data)
	}
	requireCode(t, serveProgram(t, h, protocol.ServiceDesktopFiles, protocol.OpMove, protocol.MoveFileArgs{From: to, To: filepath.Join(home, "no", "x.txt")}), api.CodeNotFound, "")
}

// A change that names the item it expects refuses another item at the path: a write, a move and a trash alike.
func TestAChangeRefusesAnItemOtherThanTheOneItExpects(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, "notes.txt")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	expected := identityOf(t, path)
	if err := os.WriteFile(path, []byte("newer text"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := realFilesHandler(t, Deps{HostProgram: true, Home: home})
	requireCode(t, serve(t, h, protocol.ServiceDesktopFiles, protocol.OpWriteText,
		protocol.WriteFileTextArgs{Path: path, Text: "x", Overwrite: true, Expect: expected}), api.CodeInvalid, "changed since")
	requireCode(t, serveProgram(t, h, protocol.ServiceDesktopFiles, protocol.OpMove,
		protocol.MoveFileArgs{From: path, To: filepath.Join(home, "moved.txt"), Expect: expected}), api.CodeInvalid, "changed since")
	if data, _ := os.ReadFile(path); string(data) != "newer text" {
		t.Fatalf("file = %q, want it untouched", data)
	}
	current := identityOf(t, path)
	mustOK(t, serve(t, h, protocol.ServiceDesktopFiles, protocol.OpWriteText, protocol.WriteFileTextArgs{Path: path, Text: "x", Overwrite: true, Expect: current}))
}

// Trash asks the user, then moves the item to the system's Trash; it never removes it itself.
func TestTrashConfirmsAndUsesTheSystemsTrash(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, "old.txt")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	shell := fake.NewShell()
	var asked []Question
	confirm := func(_ context.Context, question Question) (bool, error) {
		asked = append(asked, question)
		return len(asked) > 1, nil
	}
	h := realFilesHandler(t, Deps{HostProgram: true, Home: home, Shell: shell, Confirm: confirm})
	requireCode(t, serveProgram(t, h, protocol.ServiceDesktopFiles, protocol.OpTrash, protocol.TrashFileArgs{Path: path}), api.CodePermission, "cancelled")
	if len(shell.Calls()) != 0 {
		t.Fatalf("a declined trash reached the shell: %+v", shell.Calls())
	}
	mustOK(t, serveProgram(t, h, protocol.ServiceDesktopFiles, protocol.OpTrash, protocol.TrashFileArgs{Path: path}))
	if calls := shell.Calls(); len(calls) != 1 || calls[0].Op != fake.OpShellTrash || calls[0].Arg != path {
		t.Fatalf("shell calls = %+v", calls)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the service removed the file itself: %v", err)
	}
	if len(asked) != 2 || asked[1].Action != "move "+filepath.Join("~", "old.txt")+" to the Trash" {
		t.Fatalf("questions = %+v", asked)
	}
}
