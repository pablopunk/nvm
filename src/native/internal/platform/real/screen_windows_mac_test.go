package real

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// scriptedScreenHelper answers the screen helper's commands with envelopes and records every program it was asked to
// run, so a test sees whether the screenshot tool started.
type scriptedScreenHelper struct {
	answers map[string]string
	ran     []string
	cancel  context.CancelFunc
}

func (h *scriptedScreenHelper) Run(_ context.Context, binary string, args []string, _ []byte) (platform.HelperResult, error) {
	h.ran = append(h.ran, binary+" "+strings.Join(args, " "))
	if binary == macWindowScreenshotTool {
		return platform.HelperResult{}, nil
	}
	if args[1] == "check" && h.cancel != nil {
		h.cancel()
	}
	return platform.HelperResult{Stdout: []byte(h.answers[args[1]])}, nil
}

func (h *scriptedScreenHelper) screenshots() int {
	return len(slices.DeleteFunc(slices.Clone(h.ran), func(run string) bool { return !strings.HasPrefix(run, macWindowScreenshotTool) }))
}

func macScreenWindowsOver(answers map[string]string) (macScreenWindows, *scriptedScreenHelper) {
	scripted := &scriptedScreenHelper{answers: answers}
	return macScreenWindows{helper: macHelper{helper: scripted, binary: "helper"}, ownPID: 77}, scripted
}

var terminalWindow = platform.ScreenWindow{AppName: "Terminal", AppID: "com.apple.Terminal", PID: 9, Launch: 1700, Number: 4242, Title: "build"}

func TestTheFrontWindowIsTheExactWindowTheListNames(t *testing.T) {
	windows, scripted := macScreenWindowsOver(map[string]string{
		"front": `{"ok":true,"code":"ok","data":{"window":4242,"pid":9,"launch":1700,"app":"Terminal","title":"build"}}`,
	})
	got, err := windows.Front(context.Background(), platform.WindowApp{PID: 9, BundleID: "com.apple.Terminal"})
	if err != nil || got != terminalWindow {
		t.Fatalf("Front = %+v, %v", got, err)
	}
	if want := "helper screen front 9"; scripted.ran[0] != want {
		t.Fatalf("ran %q, want %q", scripted.ran[0], want)
	}
}

func TestTheFrontWindowRefusesNevermindNoAppAndAnotherProcess(t *testing.T) {
	windows, _ := macScreenWindowsOver(map[string]string{
		"front": `{"ok":true,"code":"ok","data":{"window":4242,"pid":10,"launch":1700}}`,
	})
	for _, app := range []platform.WindowApp{{PID: 77}, {}} {
		if _, err := windows.Front(context.Background(), app); !errors.Is(err, platform.ErrConflict) {
			t.Fatalf("Front(%+v) = %v", app, err)
		}
	}
	if _, err := windows.Front(context.Background(), platform.WindowApp{PID: 9}); err == nil {
		t.Fatal("a window of another process was taken")
	}
}

func TestACaptureChecksTheWindowBeforeTheScreenshotStarts(t *testing.T) {
	for _, tt := range []struct {
		name  string
		check string
		want  error
	}{
		{"screen recording refused", `{"ok":false,"code":"denied"}`, platform.ErrDenied},
		{"window gone, hidden or relaunched", `{"ok":false,"code":"target-lost"}`, platform.ErrTargetGone},
		{"title changed", `{"ok":true,"code":"ok","data":{"title":"secrets.txt"}}`, platform.ErrTargetChanged},
		{"helper failed", `{"ok":false,"code":"error"}`, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			windows, scripted := macScreenWindowsOver(map[string]string{"check": tt.check})
			err := windows.CaptureWindow(context.Background(), terminalWindow, "/private/x.png")
			if err == nil || (tt.want != nil && !errors.Is(err, tt.want)) {
				t.Fatalf("CaptureWindow = %v; want %v", err, tt.want)
			}
			if tt.want == nil && (errors.Is(err, platform.ErrDenied) || errors.Is(err, platform.ErrTargetGone)) {
				t.Fatalf("an unknown failure read as %v", err)
			}
			if scripted.screenshots() != 0 {
				t.Fatal("the screenshot started after a failed check")
			}
		})
	}
}

func TestACaptureOfTheAskedWindowSavesThatWindowAlone(t *testing.T) {
	windows, scripted := macScreenWindowsOver(map[string]string{"check": `{"ok":true,"code":"ok","data":{"title":"build"}}`})
	if err := windows.CaptureWindow(context.Background(), terminalWindow, "/private/x.png"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"helper screen check 9 4242 1700", macWindowScreenshotTool + " -x -o -l 4242 /private/x.png"}; !slices.Equal(scripted.ran, want) {
		t.Fatalf("ran %q, want %q", scripted.ran, want)
	}
}

func TestACaptureCancelledDuringItsCheckNeverStartsTheScreenshot(t *testing.T) {
	windows, scripted := macScreenWindowsOver(map[string]string{"check": `{"ok":true,"code":"ok","data":{"title":"build"}}`})
	ctx, cancel := context.WithCancel(context.Background())
	scripted.cancel = cancel
	if err := windows.CaptureWindow(ctx, terminalWindow, "/private/x.png"); !errors.Is(err, context.Canceled) {
		t.Fatalf("CaptureWindow = %v", err)
	}
	if scripted.screenshots() != 0 {
		t.Fatal("the screenshot started after the read was cancelled")
	}
}
