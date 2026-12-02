package services

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/platform/testpath"
)

// fakeHome is the home folder of the fake file system tests, absolute on the OS the test runs on.
var fakeHome = testpath.Abs("home", "u")

func inFakeHome(name string) string { return filepath.Join(fakeHome, name) }

// racingFS is the fake file system with a hook that runs right before the final step of a change: the no-replace
// rename of a move, or the publication of a staged write. It models a sync client or an editor that saves meanwhile.
type racingFS struct {
	*fake.FS
	beforeFinalStep func()
}

func (r *racingFS) RenameNoReplace(oldName, newName string) error {
	r.beforeFinalStep()
	return r.FS.RenameNoReplace(oldName, newName)
}

func (r *racingFS) WriteStreamWithMode(ctx context.Context, name string, source io.Reader, maxBytes int64, overwrite bool, mode fs.FileMode, admit func() error) (platform.StreamFileResult, error) {
	return r.FS.WriteStreamWithMode(ctx, name, source, maxBytes, overwrite, mode, func() error {
		r.beforeFinalStep()
		return admit()
	})
}

func fakeFilesHandler(t *testing.T, files platform.FS, deps Deps) *Handler {
	t.Helper()
	deps.Files, deps.DataRoot, deps.Clock = files, "/data", fake.NewClock()
	handler := New(deps, manifestFor("acme.files", api.CapabilityDesktopFiles))
	t.Cleanup(func() { _ = handler.Close() })
	return handler
}

// serveProgram serves a call as the built-in AI's program does.
func serveProgram(t *testing.T, h *Handler, service, op string, args any) protocol.ServiceReply {
	t.Helper()
	return serveAs(t, h, protocol.MethodProgram, service, op, args)
}

func fakeIdentity(t *testing.T, files platform.FS, path string) *platform.FileIdentity {
	t.Helper()
	identity, err := platform.ReadFileIdentity(files, path)
	if err != nil {
		t.Fatal(err)
	}
	return &identity
}

// A destination that appears after the move checked it is kept: the rename itself refuses the taken name.
func TestAMoveRefusesADestinationThatAppearsBeforeTheRename(t *testing.T) {
	files := &racingFS{FS: fake.NewFS()}
	files.Seed(inFakeHome("a.txt"), []byte("a"))
	files.beforeFinalStep = func() { files.Seed(inFakeHome("b.txt"), []byte("synced")) }
	h := fakeFilesHandler(t, files, Deps{HostProgram: true, Home: fakeHome})
	requireCode(t, serveProgram(t, h, protocol.ServiceDesktopFiles, protocol.OpMove, protocol.MoveFileArgs{From: inFakeHome("a.txt"), To: inFakeHome("b.txt")}), api.CodeInvalid, "appeared before the move")
	if data, _ := files.ReadFile(inFakeHome("b.txt")); string(data) != "synced" {
		t.Fatalf("the move replaced the new file: %q", data)
	}
	if data, _ := files.ReadFile(inFakeHome("a.txt")); string(data) != "a" {
		t.Fatalf("the source moved: %q", data)
	}
}

// A volume that cannot refuse a taken name atomically refuses the move instead of checking and renaming.
func TestAMoveRefusesWhereNoReplaceIsUnsupported(t *testing.T) {
	files := &unsupportedRenameFS{FS: fake.NewFS()}
	files.Seed(inFakeHome("a.txt"), []byte("a"))
	h := fakeFilesHandler(t, files, Deps{HostProgram: true, Home: fakeHome})
	requireCode(t, serveProgram(t, h, protocol.ServiceDesktopFiles, protocol.OpMove, protocol.MoveFileArgs{From: inFakeHome("a.txt"), To: inFakeHome("b.txt")}), api.CodeUnavailable, "cannot move without the risk")
}

type unsupportedRenameFS struct{ *fake.FS }

func (unsupportedRenameFS) RenameNoReplace(oldName, newName string) error {
	return &os.LinkError{Op: "rename", Old: oldName, New: newName, Err: platform.ErrNoReplaceUnsupported}
}

// A file an editor replaces after the write staged its text, under the same name, is kept: the host checks the file
// again right before the staged text takes its place.
func TestAnOverwriteRefusesAFileReplacedAfterStaging(t *testing.T) {
	files := &racingFS{FS: fake.NewFS()}
	files.Seed(inFakeHome("notes.txt"), []byte("old"))
	expected := fakeIdentity(t, files, inFakeHome("notes.txt"))
	files.beforeFinalStep = func() { files.Seed(inFakeHome("notes.txt"), []byte("old")) }
	h := fakeFilesHandler(t, files, Deps{HostProgram: true, Home: fakeHome})
	requireCode(t, serve(t, h, protocol.ServiceDesktopFiles, protocol.OpWriteText,
		protocol.WriteFileTextArgs{Path: inFakeHome("notes.txt"), Text: "from the AI", Overwrite: true, Expect: expected}), api.CodeInvalid, "changed since")
	if data, _ := files.ReadFile(inFakeHome("notes.txt")); string(data) != "old" {
		t.Fatalf("the replaced file was overwritten: %q", data)
	}
	assertNoStagingLeft(t, files, fakeHome)
}

// A file replaced while the user answers the Trash question is not trashed: the question bound the one it showed.
func TestTrashRefusesAFileReplacedWhileTheUserAnswers(t *testing.T) {
	files := fake.NewFS()
	files.Seed(inFakeHome("old.txt"), []byte("old"))
	shell := fake.NewShell()
	confirm := func(context.Context, Question) (bool, error) {
		files.Seed(inFakeHome("old.txt"), []byte("old"))
		return true, nil
	}
	h := fakeFilesHandler(t, files, Deps{HostProgram: true, Home: fakeHome, Shell: shell, Confirm: confirm})
	requireCode(t, serveProgram(t, h, protocol.ServiceDesktopFiles, protocol.OpTrash, protocol.TrashFileArgs{Path: inFakeHome("old.txt")}), api.CodeInvalid, "changed since")
	if len(shell.Calls()) != 0 {
		t.Fatalf("a replaced file reached the Trash: %+v", shell.Calls())
	}
}

// A staged write takes a random name it creates exclusively, so a file that holds any other name, such as the name a
// clock-based staging would have picked, is never touched, and nothing staged is left behind.
func TestAnOverwriteStagesUnderAFreshNameAndLeavesNoStaging(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, "notes.txt")
	decoy := fmt.Sprintf("%s.%d.part", path, fake.NewClock().Now().UnixNano())
	for name, text := range map[string]string{path: "old", decoy: "someone else's"} {
		if err := os.WriteFile(name, []byte(text), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	original, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	h := realFilesHandler(t, Deps{HostProgram: true, Home: home})
	mustOK(t, serve(t, h, protocol.ServiceDesktopFiles, protocol.OpWriteText,
		protocol.WriteFileTextArgs{Path: path, Text: "new", Overwrite: true, Expect: identityOf(t, path)}))
	if data, _ := os.ReadFile(decoy); string(data) != "someone else's" {
		t.Fatalf("the staging touched another file: %q", data)
	}
	if data, _ := os.ReadFile(path); string(data) != "new" {
		t.Fatalf("file = %q", data)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != original.Mode().Perm() {
		t.Fatalf("mode = %v, want the replaced file's %v", info.Mode().Perm(), original.Mode().Perm())
	}
	entries, _ := os.ReadDir(home)
	if len(entries) != 2 {
		t.Fatalf("entries = %v, want the file and the decoy only", entries)
	}
}

func assertNoStagingLeft(t *testing.T, files platform.FS, dir string) {
	t.Helper()
	entries, err := files.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Name(), "stream") || strings.HasSuffix(entry.Name(), ".part") {
			t.Fatalf("staging left behind: %s", entry.Name())
		}
	}
}
