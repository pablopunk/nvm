//go:build linux

package real

import (
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
)

const (
	noteID            = "0x600001"
	noteWindowNumber  = "6291457"
	notePID           = 4242
	noteProps         = "xprop -id " + noteID + " _NET_WM_PID WM_CLASS _NET_WM_NAME WM_NAME _NET_WM_STATE _NET_WM_WINDOW_TYPE _NET_WM_ALLOWED_ACTIONS _NET_FRAME_EXTENTS"
	noteGeometry      = "xwininfo -id " + noteID
	notePropsOutput   = "_NET_WM_PID(CARDINAL) = 4242\nWM_CLASS(STRING) = \"mousepad\", \"Mousepad\"\n_NET_WM_NAME(UTF8_STRING) = \"notes.txt\"\n"
	noteGeometryText  = "  Absolute upper-left X:  100\n  Absolute upper-left Y:  100\n  Width: 40\n  Height: 20\n"
	ownWindowsCommand = "xdotool search --onlyvisible --pid 99763"
	// paletteOverNote is the palette's client area, over the note's lower right corner.
	paletteOverNote = "  Absolute upper-left X:  120\n  Absolute upper-left Y:  110\n  Width: 720\n  Height: 470\n"
)

// capturingDesktop answers the X11 tools from the script and saves a white picture of the note's size for import.
type capturingDesktop struct {
	*scriptedDesktop
	t *testing.T
}

func (d capturingDesktop) Run(ctx context.Context, binary string, args []string, stdin []byte) (platform.HelperResult, error) {
	if binary == x11ImportBinary {
		d.scriptedDesktop.mu.Lock()
		d.scriptedDesktop.calls = append(d.scriptedDesktop.calls, binary)
		d.scriptedDesktop.mu.Unlock()
		writeWhitePicture(d.t, args[len(args)-1], 40, 20)
		return platform.HelperResult{}, nil
	}
	return d.scriptedDesktop.Run(ctx, binary, args, stdin)
}

func writeWhitePicture(t *testing.T, path string, width, height int) {
	t.Helper()
	picture := image.NewRGBA(image.Rect(0, 0, width, height))
	for x := range width {
		for y := range height {
			picture.Set(x, y, color.White)
		}
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := png.Encode(file, picture); err != nil {
		t.Fatal(err)
	}
}

func newNoteDesktop(t *testing.T) (x11ScreenWindows, *scriptedDesktop) {
	t.Helper()
	desktop := newScriptedDesktop()
	desktop.answer(noteProps, notePropsOutput)
	desktop.answer(noteGeometry, noteGeometryText)
	desktop.answer(nevermindGeometry, paletteOverNote)
	desktop.answer(ownWindowsCommand, "4194320\n")
	return x11ScreenWindows{x: x11Windows{helper: capturingDesktop{scriptedDesktop: desktop, t: t}}, ownPID: 99763}, desktop
}

var noteHint = platform.ScreenWindowHint{App: platform.WindowApp{PID: notePID}, Window: noteWindowNumber}

func TestTheX11WindowIsNamedFromTheWindowThePaletteTookTheKeyboardFrom(t *testing.T) {
	windows, desktop := newNoteDesktop(t)
	window, err := windows.Identify(context.Background(), noteHint)
	want := platform.ScreenWindow{AppName: "Mousepad", AppID: "Mousepad", PID: notePID, Key: "4242:" + noteWindowNumber, Title: "notes.txt"}
	if err != nil || window != want {
		t.Fatalf("Identify = %+v, %v; want %+v", window, err, want)
	}
	if desktop.called(x11ImportBinary) {
		t.Fatal("naming the window captured it")
	}
}

func TestTheX11IdentifyRefusesNevermindAndAWindowAnotherAppOwns(t *testing.T) {
	windows, _ := newNoteDesktop(t)
	own := platform.ScreenWindowHint{App: platform.WindowApp{PID: 99763}, Window: noteWindowNumber}
	if _, err := windows.Identify(context.Background(), own); !errors.Is(err, platform.ErrConflict) {
		t.Fatalf("Identify(Nevermind) = %v", err)
	}
	other := platform.ScreenWindowHint{App: platform.WindowApp{PID: 7}, Window: noteWindowNumber}
	if _, err := windows.Identify(context.Background(), other); !errors.Is(err, platform.ErrConflict) {
		t.Fatalf("Identify(another owner) = %v", err)
	}
}

func TestTheX11CapturePaintsThePaletteOutOfTheWindow(t *testing.T) {
	windows, _ := newNoteDesktop(t)
	window, err := windows.Identify(context.Background(), noteHint)
	if err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "capture.png")
	if err := windows.CaptureWindow(context.Background(), window, dst); err != nil {
		t.Fatal(err)
	}
	picture := decodePicture(t, dst)
	if !isBlack(picture.At(25, 15)) || !isBlack(picture.At(39, 19)) {
		t.Fatal("the palette's part of the window was not painted out")
	}
	if isBlack(picture.At(5, 5)) || isBlack(picture.At(19, 15)) || isBlack(picture.At(25, 9)) {
		t.Fatal("the window's own pixels were painted out")
	}
}

func TestTheX11CaptureRefusesAWindowThatChangedOwner(t *testing.T) {
	windows, desktop := newNoteDesktop(t)
	window, err := windows.Identify(context.Background(), noteHint)
	if err != nil {
		t.Fatal(err)
	}
	desktop.mu.Lock()
	delete(desktop.answers, noteProps)
	desktop.mu.Unlock()
	desktop.answer(noteProps, "_NET_WM_PID(CARDINAL) = 5\n")
	err = windows.CaptureWindow(context.Background(), window, filepath.Join(t.TempDir(), "capture.png"))
	if !errors.Is(err, platform.ErrTargetGone) || desktop.called(x11ImportBinary) {
		t.Fatalf("CaptureWindow = %v; want ErrTargetGone before any capture", err)
	}
}

func TestTheX11CaptureFailsWhenNevermindsWindowsCannotBeListed(t *testing.T) {
	windows, desktop := newNoteDesktop(t)
	window, err := windows.Identify(context.Background(), noteHint)
	if err != nil {
		t.Fatal(err)
	}
	desktop.mu.Lock()
	delete(desktop.answers, ownWindowsCommand)
	desktop.mu.Unlock()
	desktop.queue(ownWindowsCommand, platform.HelperResult{ExitCode: 2, Stderr: []byte("X Error")})
	if err := windows.CaptureWindow(context.Background(), window, filepath.Join(t.TempDir(), "capture.png")); !errors.Is(err, errOwnWindowsUnknown) {
		t.Fatalf("CaptureWindow = %v; want the capture refused", err)
	}
}

func TestTheX11CaptureKeepsTheWholeWindowWhenNoNevermindWindowIsShown(t *testing.T) {
	windows, desktop := newNoteDesktop(t)
	window, err := windows.Identify(context.Background(), noteHint)
	if err != nil {
		t.Fatal(err)
	}
	desktop.mu.Lock()
	delete(desktop.answers, ownWindowsCommand)
	desktop.mu.Unlock()
	desktop.queue(ownWindowsCommand, platform.HelperResult{ExitCode: 1})
	dst := filepath.Join(t.TempDir(), "capture.png")
	if err := windows.CaptureWindow(context.Background(), window, dst); err != nil {
		t.Fatal(err)
	}
	if isBlack(decodePicture(t, dst).At(25, 15)) {
		t.Fatal("a window with nothing over it was painted out")
	}
}

func decodePicture(t *testing.T, path string) image.Image {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	picture, err := png.Decode(file)
	if err != nil {
		t.Fatal(err)
	}
	return picture
}

func isBlack(c color.Color) bool {
	r, g, b, _ := c.RGBA()
	return r == 0 && g == 0 && b == 0
}
