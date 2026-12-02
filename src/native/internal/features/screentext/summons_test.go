package screentext

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/features/ocr"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/platform/testpath"
)

var editorWindow = platform.ScreenWindow{AppName: "Editor", AppID: "editor", PID: 7, Launch: 1700, Number: 41, Title: "Draft.txt"}

var editorApp = platform.WindowApp{PID: 7, BundleID: "editor"}

// summonsOverEditor is a summon over the editor, whose window's text recognition reads text.
func summonsOverEditor(text string) (*Summons, *fake.ScreenWindows, *fake.TextRecognizer) {
	windows := fake.NewScreenWindows()
	windows.Show(editorWindow)
	recognizer := fake.NewTextRecognizer()
	recognizer.ScriptEvery(platform.TextResult{Text: text})
	reader := ocr.New(ocr.Deps{Text: recognizer, Windows: windows, FS: fake.NewFS(), WindowCaptureDir: testpath.Abs("cache", "screen-reads")})
	summons := NewSummons(windows, reader)
	summons.Begin(editorApp)
	return summons, windows, recognizer
}

// resolvedEditor is the running summon with the editor's window resolved, as a question names it.
func resolvedEditor(t *testing.T, summons *Summons) Summon {
	t.Helper()
	summon, err := summons.Current()
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := summons.Resolve(context.Background(), summon)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

func TestASummonRecordsOnlyTheAppAndAsksTheWindowSystemNothing(t *testing.T) {
	summons, windows, recognizer := summonsOverEditor("hello")
	summon, err := summons.Current()
	if err != nil || summon.App != editorApp || summon.Window != (platform.ScreenWindow{}) {
		t.Fatalf("Current = %+v, %v; want the editor app and no window", summon, err)
	}
	if len(windows.Resolves()) != 0 || len(windows.Captures()) != 0 || len(recognizer.Calls()) != 0 {
		t.Fatal("the summon asked the window system, captured or read")
	}
}

func TestAQuestionResolvesTheFrontWindowAndTheReadCapturesOnlyThatWindow(t *testing.T) {
	summons, windows, _ := summonsOverEditor("panic: index out of range")
	summon := resolvedEditor(t, summons)
	if summon.Window != editorWindow {
		t.Fatalf("resolved %+v; want the editor's window", summon.Window)
	}
	if len(windows.Captures()) != 0 {
		t.Fatal("resolving the window captured it")
	}
	text, err := summons.Read(context.Background(), summon)
	if err != nil || text != "panic: index out of range" {
		t.Fatalf("Read = %q, %v", text, err)
	}
	if captures := windows.Captures(); len(captures) != 1 || captures[0].Window != editorWindow {
		t.Fatalf("captures = %+v; want the editor's window once", captures)
	}
}

func TestAFloatingPanelOrSheetInFrontIsRefusedWithGuidance(t *testing.T) {
	summons, windows, _ := summonsOverEditor("secret")
	windows.ShowPanelInFront()
	summon, err := summons.Current()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := summons.Resolve(context.Background(), summon); !errors.Is(err, ErrBringWindowToFront) {
		t.Fatalf("Resolve = %v; want bring the window to the front", err)
	}
	if !strings.Contains(ErrBringWindowToFront.Error(), "Bring the window to the front") {
		t.Fatalf("the refusal does not say what to do: %q", ErrBringWindowToFront)
	}
	if len(windows.Captures()) != 0 {
		t.Fatal("an ambiguous window was captured")
	}
}

func TestAReadForAnEndedSummonCapturesNothing(t *testing.T) {
	summons, windows, _ := summonsOverEditor("secret")
	summon := resolvedEditor(t, summons)
	summons.End()
	if _, err := summons.Read(context.Background(), summon); !errors.Is(err, ErrSummonChanged) {
		t.Fatalf("Read after the end = %v", err)
	}
	if _, err := summons.Resolve(context.Background(), summon); !errors.Is(err, ErrSummonChanged) {
		t.Fatalf("Resolve after the end = %v", err)
	}
	summons.Begin(editorApp)
	if _, err := summons.Read(context.Background(), summon); !errors.Is(err, ErrSummonChanged) {
		t.Fatalf("Read after the next summon = %v", err)
	}
	if len(windows.Captures()) != 0 {
		t.Fatal("a read for another summon captured the window")
	}
}

// An End that returns while a read waits at its capture's admission has cancelled that read: the capture never starts.
func TestEndingTheSummonCancelsAReadAtItsCaptureAdmission(t *testing.T) {
	summons, windows, _ := summonsOverEditor("secret")
	summon := resolvedEditor(t, summons)
	reached, release := windows.HoldCaptureAdmission()
	result := make(chan error, 1)
	go func() {
		_, err := summons.Read(context.Background(), summon)
		result <- err
	}()
	<-reached
	summons.End()
	release()
	if err := <-result; !errors.Is(err, ErrSummonChanged) {
		t.Fatalf("Read = %v; want the summon changed", err)
	}
	if len(windows.Captures()) != 0 {
		t.Fatal("the capture started after the summon ended")
	}
}

// A window that changes between the approval and the capture is refused before anything is drawn.
func TestReadFailuresBeforeTheCaptureSayWhyInTheUsersWords(t *testing.T) {
	for _, tt := range []struct {
		name  string
		setup func(*fake.ScreenWindows)
		want  error
	}{
		{"screen recording refused", func(w *fake.ScreenWindows) { w.FailCapture(platform.ErrDenied) }, ErrScreenDenied},
		{"window closed, hidden or relaunched", func(w *fake.ScreenWindows) { w.Close() }, ErrWindowGone},
		{"window title changed after the approval", func(w *fake.ScreenWindows) { w.Retitle("Passwords.txt") }, ErrWindowChanged},
		{"tool failed", func(w *fake.ScreenWindows) { w.FailCapture(errors.New("window 41 shows: hunter2")) }, ErrScreenReadFailed},
	} {
		t.Run(tt.name, func(t *testing.T) {
			summons, windows, _ := summonsOverEditor("text")
			summon := resolvedEditor(t, summons)
			tt.setup(windows)
			if _, err := summons.Read(context.Background(), summon); !errors.Is(err, tt.want) {
				t.Fatalf("Read = %v; want %v", err, tt.want)
			}
			if len(windows.Captures()) != 0 || windows.Discarded() != 0 {
				t.Fatal("a failed check still captured")
			}
		})
	}
}

// A window that changes while it is captured is refused after the capture, and its picture is discarded.
func TestAChangeDuringTheCaptureDiscardsThePicture(t *testing.T) {
	for _, tt := range []struct {
		name   string
		change func(*fake.ScreenWindows)
		want   error
	}{
		{"title changed", func(w *fake.ScreenWindows) { w.Retitle("Passwords.txt") }, ErrWindowChanged},
		{"window closed", func(w *fake.ScreenWindows) { w.Close() }, ErrWindowGone},
	} {
		t.Run(tt.name, func(t *testing.T) {
			summons, windows, recognizer := summonsOverEditor("secret")
			summon := resolvedEditor(t, summons)
			windows.ChangeDuringCapture(func() { tt.change(windows) })
			if _, err := summons.Read(context.Background(), summon); !errors.Is(err, tt.want) {
				t.Fatalf("Read = %v; want %v", err, tt.want)
			}
			if windows.Discarded() != 1 || len(windows.Captures()) != 0 || len(recognizer.Calls()) != 0 {
				t.Fatalf("discarded %d, written %d, recognized %d; want the picture discarded unread",
					windows.Discarded(), len(windows.Captures()), len(recognizer.Calls()))
			}
		})
	}
}

func TestAWindowMismatchTellsTheUserToReopenThePaletteAndAskAgain(t *testing.T) {
	for _, err := range []error{ErrWindowChanged, ErrWindowGone} {
		if !strings.Contains(err.Error(), "Open the palette over the window again and ask again") {
			t.Fatalf("%q does not say to reopen the palette over the window and ask again", err)
		}
	}
}

func TestASummonWithNoAppRefuses(t *testing.T) {
	windows := fake.NewScreenWindows()
	summons := NewSummons(windows, ocr.New(ocr.Deps{}))
	if _, err := summons.Current(); !errors.Is(err, ErrNoRecordedApp) {
		t.Fatalf("Current before any summon = %v", err)
	}
	summons.Begin(platform.WindowApp{})
	if _, err := summons.Current(); !errors.Is(err, ErrNoRecordedApp) {
		t.Fatalf("Current = %v", err)
	}
	if _, err := summons.Read(context.Background(), Summon{Generation: 1}); !errors.Is(err, ErrNoRecordedApp) {
		t.Fatalf("Read = %v", err)
	}
	if len(windows.Resolves()) != 0 {
		t.Fatal("a summon with no app asked the window system")
	}
}
