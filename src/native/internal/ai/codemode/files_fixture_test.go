package codemode

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// filesFixture is a runner whose programs change files in a temporary home folder on the real disk, with a fake Trash.
type filesFixture struct {
	*fixture
	home  string
	shell *fake.Shell
}

func newFilesFixture(t *testing.T) *filesFixture {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	shell := fake.NewShell()
	f := newFixture(t, func(opts *Options) {
		opts.Home, opts.Shell, opts.Canonicalize = home, shell, filepath.EvalSymlinks
	})
	files := &filesFixture{fixture: f, home: home, shell: shell}
	files.mkdir("Documents")
	return files
}

// path is a platform-absolute path under the fixture's home folder.
func (f *filesFixture) path(parts ...string) string {
	return filepath.Join(append([]string{f.home}, parts...)...)
}

func (f *filesFixture) mkdir(parts ...string) {
	f.t.Helper()
	if err := os.MkdirAll(f.path(parts...), 0o755); err != nil {
		f.t.Fatal(err)
	}
}

func (f *filesFixture) write(text string, parts ...string) {
	f.t.Helper()
	if err := os.WriteFile(f.path(parts...), []byte(text), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *filesFixture) read(parts ...string) (string, bool) {
	data, err := os.ReadFile(f.path(parts...))
	return string(data), err == nil
}

// writeProgram is a program that writes text to path, as the model would send it.
func writeProgram(path, text string, overwrite bool) string {
	return fmt.Sprintf("ref, err := ctx.Desktop().Files().WriteText(%s, %s, %t)\nif err != nil { return nil, err }\nreturn ref.Path, nil",
		strconv.Quote(path), strconv.Quote(text), overwrite)
}

func moveProgram(from, to string) string {
	return fmt.Sprintf("ref, err := ctx.Desktop().Files().Move(%s, %s)\nif err != nil { return nil, err }\nreturn ref.Path, nil",
		strconv.Quote(from), strconv.Quote(to))
}

func trashProgram(path string) string {
	return fmt.Sprintf("return nil, ctx.Desktop().Files().Trash(%s)", strconv.Quote(path))
}

// symlinkOrSkip makes a symbolic link, or skips where the system does not let the test make one, as Windows without
// developer mode.
func symlinkOrSkip(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symbolic links are not available here: %v", err)
	}
}

func (f *filesFixture) trashed() []string {
	var paths []string
	for _, call := range f.shell.Calls() {
		if call.Op == fake.OpShellTrash {
			paths = append(paths, call.Arg)
		}
	}
	return paths
}

// fileCall is a files service call with args, as the program's child sends it.
func fileCall(t *testing.T, op string, args map[string]any) protocol.ServiceCall {
	t.Helper()
	raw, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	return protocol.ServiceCall{Service: protocol.ServiceDesktopFiles, Op: op, Args: raw}
}
