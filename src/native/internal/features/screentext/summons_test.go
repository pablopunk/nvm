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

var editorWindow = platform.ScreenWindow{AppName: "Editor", AppID: "editor", PID: 7, Key: "7:41", Title: "Draft.txt"}

var editorHint = platform.ScreenWindowHint{App: platform.WindowApp{PID: 7, BundleID: "editor"}}

// summonsOverEditor is a summon over the editor's window, whose text recognition reads text.
func summonsOverEditor(text string) (*Summons, *fake.ScreenWindows, *fake.TextRecognizer) {
	windows := fake.NewScreenWindows()
	windows.Show(editorWindow)
	recognizer := fake.NewTextRecognizer()
	recognizer.ScriptEvery(platform.TextResult{Text: text})
	reader := ocr.New(ocr.Deps{Text: recognizer, Windows: windows, FS: fake.NewFS(), TempDir: testpath.Abs("tmp")})
	summons := NewSummons(windows, reader)
	summons.Begin(editorHint)
	return summons, windows, recognizer
}

func TestASummonNamesTheWindowAndCapturesNothing(t *testing.T) {
	summons, windows, recognizer := summonsOverEditor("hello")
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
	summons.Begin(editorHint)
	if _, err := summons.Read(context.Background(), summon); !errors.Is(err, ErrSummonChanged) {
		t.Fatalf("Read after the next summon = %v", err)
	}
	if len(windows.Captures()) != 0 {
		t.Fatal("a read for another summon captured the window")
	}
}

func TestReadFailuresSayWhyInTheUsersWords(t *testing.T) {
	for _, tt := range []struct {
		name  string
		setup func(*fake.ScreenWindows)
		want  error
	}{
		{"screen recording refused", func(w *fake.ScreenWindows) { w.FailCapture(platform.ErrDenied) }, ErrScreenDenied},
		{"window closed", func(w *fake.ScreenWindows) { w.Close() }, ErrWindowGone},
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
		})
	}
}

func TestASummonThatNamedNoWindowRefuses(t *testing.T) {
	windows := fake.NewScreenWindows()
	windows.FailIdentify(platform.ErrNotFound)
	summons := NewSummons(windows, ocr.New(ocr.Deps{}))
	summons.Begin(editorHint)
	if _, err := summons.Current(); !errors.Is(err, ErrNoRecordedWindow) {
		t.Fatalf("Current = %v", err)
	}
	if _, err := NewSummons(windows, nil).Current(); !errors.Is(err, ErrNoRecordedWindow) {
		t.Fatalf("Current before any summon = %v", err)
	}
}
