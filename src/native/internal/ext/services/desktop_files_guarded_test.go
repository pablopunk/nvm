package services

import (
	"context"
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
	"github.com/pablopunk/nvm/native/internal/platform/real"
)

// Move and Trash are the built-in AI's alone: an extension's services refuse them under every request, a palette action
// and a scheduled job's run included, whatever the extension declares; the program's services answer only the program.
func TestMoveAndTrashAreRefusedToEveryExtensionCaller(t *testing.T) {
	files := fake.NewFS()
	files.Seed(inFakeHome("a.txt"), []byte("a"))
	asked := false
	confirm := func(context.Context, Question) (bool, error) { asked = true; return true, nil }
	move := protocol.MoveFileArgs{From: inFakeHome("a.txt"), To: inFakeHome("b.txt")}
	trash := protocol.TrashFileArgs{Path: inFakeHome("a.txt")}
	extension := fakeFilesHandler(t, files, Deps{Home: fakeHome, Shell: fake.NewShell(), Confirm: confirm})
	for _, method := range []string{protocol.MethodRun, protocol.MethodSearch, protocol.MethodLoad, protocol.MethodAITool, protocol.MethodProgram, ""} {
		requireCode(t, serveAs(t, extension, method, protocol.ServiceDesktopFiles, protocol.OpMove, move), api.CodePermission, "extensions cannot")
		requireCode(t, serveAs(t, extension, method, protocol.ServiceDesktopFiles, protocol.OpTrash, trash), api.CodePermission, "extensions cannot")
	}
	program := fakeFilesHandler(t, files, Deps{HostProgram: true, Home: fakeHome, Shell: fake.NewShell(), Confirm: confirm})
	requireCode(t, serveAs(t, program, protocol.MethodRun, protocol.ServiceDesktopFiles, protocol.OpMove, move), api.CodePermission, "extensions cannot")
	if _, err := files.Lstat(inFakeHome("b.txt")); err == nil || asked {
		t.Fatalf("a refused call moved (%v) or asked (%v)", err == nil, asked)
	}
	mustOK(t, serveProgram(t, program, protocol.ServiceDesktopFiles, protocol.OpMove, move))
}

// replacingShell replaces the item right before the guarded Trash checks it, after the user answered: an editor's save
// landing between the last check and the dispatch.
type replacingShell struct {
	*fake.Shell
	replace func()
}

func (s replacingShell) TrashUnchanged(path string, unchanged func() error) error {
	s.replace()
	return s.Shell.TrashUnchanged(path, unchanged)
}

// The Trash checks the item the question showed on the dispatching thread, right before the dispatch, so a file
// replaced after the answer is left in place.
func TestTrashRefusesAFileReplacedBetweenTheAnswerAndTheDispatch(t *testing.T) {
	files := fake.NewFS()
	files.Seed(inFakeHome("old.txt"), []byte("old"))
	shell := replacingShell{Shell: fake.NewShell(), replace: func() { files.Seed(inFakeHome("old.txt"), []byte("old")) }}
	confirm := func(context.Context, Question) (bool, error) { return true, nil }
	h := fakeFilesHandler(t, files, Deps{HostProgram: true, Home: fakeHome, Shell: shell, Confirm: confirm})
	requireCode(t, serveProgram(t, h, protocol.ServiceDesktopFiles, protocol.OpTrash, protocol.TrashFileArgs{Path: inFakeHome("old.txt")}), api.CodeInvalid, "changed since")
	if len(shell.Calls()) != 0 {
		t.Fatalf("a replaced file reached the Trash: %+v", shell.Calls())
	}
}

// chmodCountingFS counts Chmod calls, so a test sees a write that sets permissions on the published path afterwards.
type chmodCountingFS struct {
	*fake.FS
	chmods int
}

func (c *chmodCountingFS) Chmod(name string, mode fs.FileMode) error {
	c.chmods++
	return c.FS.Chmod(name, mode)
}

// A replaced file keeps the permissions of the file it replaces, set on the staged file before it is published: the
// write never changes the mode of the published path afterwards.
func TestAnOverwriteKeepsTheReplacedModeWithoutChangingThePublishedPath(t *testing.T) {
	files := &chmodCountingFS{FS: fake.NewFS()}
	path := inFakeHome("notes.txt")
	if err := files.MkdirAll(fakeHome, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := files.WriteFile(path, []byte("old"), 0o640); err != nil {
		t.Fatal(err)
	}
	original, err := files.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	h := fakeFilesHandler(t, files, Deps{Home: fakeHome})
	mustOK(t, serve(t, h, protocol.ServiceDesktopFiles, protocol.OpWriteText,
		protocol.WriteFileTextArgs{Path: path, Text: "new", Overwrite: true, Expect: fakeIdentity(t, files, path)}))
	info, err := files.Lstat(path)
	if err != nil || info.Mode().Perm() != original.Mode().Perm() || files.chmods != 0 {
		t.Fatalf("mode = %v (want %v), chmods = %d, err = %v", info.Mode().Perm(), original.Mode().Perm(), files.chmods, err)
	}
}

// stagingWatchFS is the real file system with a hook that runs right before a staged write is published.
type stagingWatchFS struct {
	realStagingFS
	beforePublish func()
}

type realStagingFS interface {
	platform.FS
	platform.FileIdentities
	platform.ModedStreamFiles
}

func (w stagingWatchFS) WriteStreamWithMode(ctx context.Context, name string, source io.Reader, maxBytes int64, overwrite bool, mode fs.FileMode, admit func() error) (platform.StreamFileResult, error) {
	return w.realStagingFS.WriteStreamWithMode(ctx, name, source, maxBytes, overwrite, mode, func() error {
		w.beforePublish()
		return admit()
	})
}

// On the real disk the staged file already has the replaced file's permissions before it is published.
func TestTheStagedFileHasTheReplacedModeBeforePublication(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, "notes.txt")
	if err := os.WriteFile(path, []byte("old"), 0o640); err != nil {
		t.Fatal(err)
	}
	original, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	disk, ok := real.NewPorts().FS.(realStagingFS)
	if !ok {
		t.Fatal("the real file system cannot stage with a mode")
	}
	var staged []fs.FileMode
	files := stagingWatchFS{realStagingFS: disk, beforePublish: func() { staged = stagedModes(t, home) }}
	h := fakeFilesHandler(t, files, Deps{Home: home})
	mustOK(t, serve(t, h, protocol.ServiceDesktopFiles, protocol.OpWriteText,
		protocol.WriteFileTextArgs{Path: path, Text: "new", Overwrite: true, Expect: identityOf(t, path)}))
	if len(staged) != 1 || staged[0] != original.Mode().Perm() {
		t.Fatalf("staged modes = %v, want one with %v", staged, original.Mode().Perm())
	}
}

func stagedModes(t *testing.T, dir string) []fs.FileMode {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var modes []fs.FileMode
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".nvm-stream-") {
			info, err := entry.Info()
			if err != nil {
				t.Fatal(err)
			}
			modes = append(modes, info.Mode().Perm())
		}
	}
	return modes
}
