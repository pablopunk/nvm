package screentext

import (
	"context"
	"errors"
	"testing"

	"github.com/pablopunk/nvm/native/internal/features/ocr"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/platform/testpath"
)

var editorWindow = platform.ScreenWindow{AppName: "Editor", AppID: "editor", PID: 7, Launch: 1700, Number: 41, Title: "Draft.txt"}

var editorApp = platform.WindowApp{PID: 7, BundleID: "editor"}

// summonsOverEditor is a summon over the editor's window, whose text recognition reads text.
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

func TestASummonSamplesTheExactWindowAtOnceAndCapturesNothing(t *testing.T) {
	summons, windows, recognizer := summonsOverEditor("hello")
	if apps := windows.Apps(); len(apps) != 1 || apps[0] != editorApp {
		t.Fatalf("the summon sampled %+v; want the editor once, before Begin returned", apps)
	}
	summon, err := summons.Current()
	if err != nil || summon.Window != editorWindow {
		t.Fatalf("Current = %+v, %v; want the editor's window", summon, err)
	}
	if len(windows.Captures()) != 0 || len(recognizer.Calls()) != 0 {
		t.Fatal("the summon captured or read the window")
	}
}

func TestAReadCapturesOnlyTheRecordedWindowAndReturnsItsText(t *testing.T) {
	summons, windows, _ := summonsOverEditor("panic: index out of range")
	summon, err := summons.Current()
	if err != nil {
		t.Fatal(err)
	}
	text, err := summons.Read(context.Background(), summon)
	if err != nil || text != "panic: index out of range" {
		t.Fatalf("Read = %q, %v", text, err)
	}
	if captures := windows.Captures(); len(captures) != 1 || captures[0].Window != editorWindow {
		t.Fatalf("captures = %+v; want the editor's window once", captures)
	}
}

func TestAReadForAnEndedSummonCapturesNothing(t *testing.T) {
	summons, windows, _ := summonsOverEditor("secret")
	summon, err := summons.Current()
	if err != nil {
		t.Fatal(err)
	}
	summons.End()
	if _, err := summons.Read(context.Background(), summon); !errors.Is(err, ErrSummonChanged) {
		t.Fatalf("Read after the end = %v", err)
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
	summon, err := summons.Current()
	if err != nil {
		t.Fatal(err)
	}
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

func TestReadFailuresSayWhyInTheUsersWords(t *testing.T) {
	for _, tt := range []struct {
		name  string
		setup func(*fake.ScreenWindows)
		want  error
	}{
		{"screen recording refused", func(w *fake.ScreenWindows) { w.FailCapture(platform.ErrDenied) }, ErrScreenDenied},
		{"window closed, hidden or relaunched", func(w *fake.ScreenWindows) { w.Close() }, ErrWindowGone},
		{"window title changed", func(w *fake.ScreenWindows) { w.Retitle("Passwords.txt") }, ErrWindowChanged},
		{"tool failed", func(w *fake.ScreenWindows) { w.FailCapture(errors.New("window 41 shows: hunter2")) }, ErrScreenReadFailed},
	} {
		t.Run(tt.name, func(t *testing.T) {
			summons, windows, _ := summonsOverEditor("text")
			summon, err := summons.Current()
			if err != nil {
				t.Fatal(err)
			}
			tt.setup(windows)
			if _, err := summons.Read(context.Background(), summon); !errors.Is(err, tt.want) {
				t.Fatalf("Read = %v; want %v", err, tt.want)
			}
			if len(windows.Captures()) != 0 {
				t.Fatal("a failed check still captured")
			}
		})
	}
}

func TestASummonWithNoExactWindowRefuses(t *testing.T) {
	windows := fake.NewScreenWindows()
	windows.FailFront(platform.ErrNotFound)
	summons := NewSummons(windows, ocr.New(ocr.Deps{}))
	summons.Begin(editorApp)
	if _, err := summons.Current(); !errors.Is(err, ErrNoRecordedWindow) {
		t.Fatalf("Current = %v", err)
	}
	if _, err := summons.Read(context.Background(), Summon{Generation: 1}); !errors.Is(err, ErrNoRecordedWindow) {
		t.Fatalf("Read = %v", err)
	}
	if _, err := NewSummons(windows, nil).Current(); !errors.Is(err, ErrNoRecordedWindow) {
		t.Fatalf("Current before any summon = %v", err)
	}
}
