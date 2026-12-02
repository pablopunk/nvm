package ocr

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/platform/testpath"
)

var windowCaptures = testpath.Abs("cache", "nvm", "screen-reads")

// inspectingWindows records, during the capture, the modes of the file it was given and of its folder.
type inspectingWindows struct {
	fsys       *fake.FS
	dst        string
	fileMode   fs.FileMode
	folderMode fs.FileMode
	rootMode   fs.FileMode
	err        error
}

func (w *inspectingWindows) ResolveFront(context.Context, platform.WindowApp) (platform.ScreenWindow, error) {
	return platform.ScreenWindow{}, platform.ErrNotFound
}

func (w *inspectingWindows) CaptureWindow(_ context.Context, _ platform.ScreenWindow, dst string) error {
	w.dst = dst
	w.fileMode = modeOf(w.fsys, dst)
	w.folderMode = modeOf(w.fsys, filepath.Dir(dst))
	w.rootMode = modeOf(w.fsys, windowCaptures)
	return w.err
}

func modeOf(fsys *fake.FS, name string) fs.FileMode {
	info, err := fsys.Stat(name)
	if err != nil {
		return 0
	}
	return info.Mode().Perm()
}

func windowDeskWith(captureErr error) (*Service, *inspectingWindows, *fake.FS) {
	fsys := fake.NewFS()
	windows := &inspectingWindows{fsys: fsys, err: captureErr}
	text := fake.NewTextRecognizer()
	text.ScriptEvery(invoiceResult())
	return New(Deps{Text: text, Windows: windows, FS: fsys, TempDir: tempFolder, WindowCaptureDir: windowCaptures}), windows, fsys
}

func TestAWindowIsCapturedIntoAPrivateFolderOfItsOwnAndBothAreRemoved(t *testing.T) {
	for _, captureErr := range []error{nil, errors.New("capture failed")} {
		svc, windows, fsys := windowDeskWith(captureErr)
		_, err := svc.Window(context.Background(), platform.ScreenWindow{PID: 9, Number: 4}, Options{})
		if (err != nil) != (captureErr != nil) {
			t.Fatalf("Window = %v", err)
		}
		if !strings.HasPrefix(windows.dst, windowCaptures+string(filepath.Separator)) || filepath.Dir(filepath.Dir(windows.dst)) != windowCaptures {
			t.Fatalf("captured to %q, not a folder of its own under the private folder", windows.dst)
		}
		if windows.fileMode != 0o600 || windows.folderMode != 0o700 || windows.rootMode != 0o700 {
			t.Fatalf("modes file %o folder %o root %o; want 600, 700, 700", windows.fileMode, windows.folderMode, windows.rootMode)
		}
		for _, path := range fsys.Paths() {
			if strings.HasPrefix(path, filepath.ToSlash(windows.dst)) || path == filepath.ToSlash(filepath.Dir(windows.dst)) {
				t.Fatalf("%s outlived the read", path)
			}
		}
	}
}

func TestAWindowReadNeedsThePrivateFolder(t *testing.T) {
	svc := New(Deps{Text: fake.NewTextRecognizer(), Windows: &inspectingWindows{}, FS: fake.NewFS(), TempDir: tempFolder})
	if _, err := svc.Window(context.Background(), platform.ScreenWindow{}, Options{}); !errors.Is(err, ErrNoTempFolder) {
		t.Fatalf("Window = %v", err)
	}
	if svc.Availability(platform.NewCapabilities(platform.AllCapabilities()...)).Window {
		t.Fatal("a window read is offered without its private folder")
	}
}

func TestClearingWindowCapturesRemovesWhatACrashLeft(t *testing.T) {
	fsys := fake.NewFS()
	left := filepath.Join(windowCaptures, "nvm-ocr-1", windowCaptureFile)
	if err := fsys.MkdirAll(filepath.Dir(left), 0o700); err != nil {
		t.Fatal(err)
	}
	fsys.Seed(left, []byte("png"))
	fsys.Seed(filepath.Join(windowCaptures, "stray.png"), []byte("png"))
	ClearWindowCaptures(fsys, windowCaptures)
	for _, path := range fsys.Paths() {
		if strings.HasPrefix(path, filepath.ToSlash(windowCaptures)+"/") {
			t.Fatalf("%s is left after the startup clean", path)
		}
	}
	ClearWindowCaptures(fake.NewFS(), windowCaptures)
}
