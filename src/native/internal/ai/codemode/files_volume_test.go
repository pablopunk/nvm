package codemode

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/real"
)

// mountedFS is the real file system with one folder reported on another device, as a disk mounted below home is.
type mountedFS struct {
	platform.FS
	mount string
}

func (m mountedFS) FileIdentity(path string) (platform.FileIdentity, error) {
	identity, err := platform.ReadFileIdentity(m.FS, path)
	if err == nil && (path == m.mount || strings.HasPrefix(path, m.mount+string(filepath.Separator))) {
		identity.Device = "mounted-disk"
	}
	return identity, err
}

// A change that would land on another volume mounted below home is refused, for an existing item and for a new name.
func TestAChangeOnAVolumeMountedBelowHomeIsRefused(t *testing.T) {
	f := newFilesFixture(t)
	f.mkdir("Documents", "USB")
	f.write("x", "Documents", "USB", "old.txt")
	f.write("x", "Documents", "here.txt")
	host := newFileHost(f.home, mountedFS{FS: real.NewPorts().FS, mount: f.path("Documents", "USB")}, filepath.EvalSymlinks)
	for _, target := range []string{f.path("Documents", "USB", "old.txt"), f.path("Documents", "USB", "new.txt"), f.path("Documents", "USB")} {
		if _, err := host.changeablePath(target); err == nil || !strings.Contains(err.Error(), "another disk or volume") {
			t.Fatalf("changeablePath(%s) = %v, want the volume refusal", target, err)
		}
	}
	if _, err := host.changeablePath(f.path("Documents", "here.txt")); err != nil {
		t.Fatalf("a plain home file was refused: %v", err)
	}
}

// A file system that cannot name its items' volume refuses every change rather than skipping the check.
func TestAChangeIsRefusedWhenTheVolumeCannotBeTold(t *testing.T) {
	f := newFilesFixture(t)
	host := newFileHost(f.home, struct{ platform.FS }{real.NewPorts().FS}, filepath.EvalSymlinks)
	if _, err := host.changeablePath(f.path("Documents", "a.txt")); err == nil {
		t.Fatal("a change ran without a volume check")
	}
}

// A path that renders differently from what it is, or that is not UTF-8, is refused before it reaches a question.
func TestAPathTheQuestionCannotShowExactlyIsRefused(t *testing.T) {
	f := newFilesFixture(t)
	host := newFileHost(f.home, real.NewPorts().FS, filepath.EvalSymlinks)
	for name, target := range map[string]string{
		"a combining grapheme joiner": f.path("Documents", "a\u034fb.txt"),
		"a zero width joiner":         f.path("Documents", "a\u200db.txt"),
		"bytes that are not UTF-8":    f.path("Documents", "a\xffb.txt"),
	} {
		if _, err := host.changeablePath(target); err == nil {
			t.Fatalf("a path with %s was accepted", name)
		}
	}
}
