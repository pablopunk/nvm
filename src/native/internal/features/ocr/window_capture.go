package ocr

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"strconv"
	"syscall"

	"github.com/pablopunk/nvm/native/internal/logx"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// Private folder modes: only the user reads a window capture, and only while it is recognized.
const (
	privateFolderMode = 0o700
	privateFileMode   = 0o600
)

// windowCaptureFile is the capture's name inside its own folder.
const windowCaptureFile = "window.png"

// Window reads the text that window shows, captured alone: no other window, the palette included, is in the picture.
// The picture lives in a folder of its own under WindowCaptureDir, made for this read only, and both are removed
// before Window returns.
func (s *Service) Window(ctx context.Context, window platform.ScreenWindow, opts Options) (platform.TextResult, error) {
	reading, err := s.window(ctx, window, opts, readText)
	return reading.Text, err
}

// WindowReading is the text a window shows and, when asked for, the PNG it was read from.
type WindowReading struct {
	Text platform.TextResult
	PNG  []byte
}

// WindowWithPicture is Window that also returns the PNG of the capture, for the one caller that sends the picture on.
// The files are removed before it returns; the bytes are the caller's to keep or drop.
func (s *Service) WindowWithPicture(ctx context.Context, window platform.ScreenWindow, opts Options) (WindowReading, error) {
	return s.window(ctx, window, opts, readText|readPicture)
}

// WindowPicture is the PNG of window captured alone, with no recognition: for a caller that sends the picture on and
// reads its text only when it must. The files are removed before it returns.
func (s *Service) WindowPicture(ctx context.Context, window platform.ScreenWindow, opts Options) ([]byte, error) {
	reading, err := s.window(ctx, window, opts, readPicture)
	return reading.PNG, err
}

// windowParts say what a window capture is used for: its text, its picture, or both.
type windowParts int

const (
	readText windowParts = 1 << iota
	readPicture
)

func (s *Service) window(ctx context.Context, window platform.ScreenWindow, opts Options, parts windowParts) (WindowReading, error) {
	if s == nil || s.deps.Windows == nil || s.deps.Text == nil || s.deps.FS == nil {
		return WindowReading{}, platform.ErrUnsupported
	}
	if s.deps.WindowCaptureDir == "" {
		return WindowReading{}, ErrNoTempFolder
	}
	ctx, cancel := context.WithTimeout(ctx, boundedTimeout(opts.Timeout))
	defer cancel()
	dst, err := s.newPrivateCaptureFile(s.deps.WindowCaptureDir)
	if err != nil {
		return WindowReading{}, err
	}
	defer s.removeCaptureFile(dst)
	if err := s.deps.Windows.CaptureWindow(ctx, window, dst); err != nil {
		return WindowReading{}, err
	}
	var reading WindowReading
	if parts&readText != 0 {
		if reading.Text, err = s.recognize(ctx, dst, opts.Languages); err != nil {
			return WindowReading{}, err
		}
	}
	if parts&readPicture != 0 {
		reading.PNG, err = s.deps.FS.ReadFile(dst)
	}
	return reading, err
}

// newPrivateCaptureFile makes root and, in it, a folder only the user can open for one capture, and the empty file the capture writes.
func (s *Service) newPrivateCaptureFile(root string) (string, error) {
	name, err := captureName()
	if err != nil {
		return "", err
	}
	folder := filepath.Join(root, name)
	for _, dir := range []string{root, folder} {
		if err := s.deps.FS.MkdirAll(dir, privateFolderMode); err != nil {
			return "", err
		}
		if err := s.deps.FS.Chmod(dir, privateFolderMode); err != nil {
			return "", err
		}
	}
	dst := filepath.Join(folder, windowCaptureFile)
	if err := s.deps.FS.CreateExclusive(dst, nil, privateFileMode); err != nil {
		_ = s.deps.FS.Remove(folder)
		return "", err
	}
	return dst, nil
}

// removeCaptureFile removes a capture and its folder, logging only the code of a removal that failed.
func (s *Service) removeCaptureFile(dst string) {
	logRemovalFailure(s.deps.FS.Remove(dst))
	logRemovalFailure(s.deps.FS.Remove(filepath.Dir(dst)))
}

// ClearWindowCaptures removes what a crash left of window captures under dir: each capture's folder and its files. It
// runs at startup, before any read.
func ClearWindowCaptures(fsys platform.FS, dir string) {
	folders, err := fsys.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	logRemovalFailure(err)
	for _, folder := range folders {
		path := filepath.Join(dir, folder.Name())
		if folder.IsDir() {
			clearFolderFiles(fsys, path)
		}
		logRemovalFailure(fsys.Remove(path))
	}
}

func clearFolderFiles(fsys platform.FS, folder string) {
	files, err := fsys.ReadDir(folder)
	logRemovalFailure(err)
	for _, file := range files {
		logRemovalFailure(fsys.Remove(filepath.Join(folder, file.Name())))
	}
}

// logRemovalFailure logs a failed removal by its code only: a path names the capture, and no message says more.
func logRemovalFailure(err error) {
	if err == nil || errors.Is(err, fs.ErrNotExist) {
		return
	}
	logx.Default().Warn("ocr.window_capture.remove_failed", logx.F{"code": removalCode(err)})
}

// removalCode is the system's error number, or "other" when the failure carries none.
func removalCode(err error) string {
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return "errno-" + strconv.Itoa(int(errno))
	}
	return "other"
}
