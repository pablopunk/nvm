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
// run and the input it was given.
type scriptedScreenHelper struct {
	answers map[string]string
	ran     []string
	inputs  []string
}

func (h *scriptedScreenHelper) Run(_ context.Context, binary string, args []string, stdin []byte) (platform.HelperResult, error) {
	h.ran = append(h.ran, binary+" "+strings.Join(args, " "))
	h.inputs = append(h.inputs, string(stdin))
	return platform.HelperResult{Stdout: []byte(h.answers[args[1]])}, nil
}

func macScreenWindowsOver(answers map[string]string) (macScreenWindows, *scriptedScreenHelper) {
	scripted := &scriptedScreenHelper{answers: answers}
	return macScreenWindows{helper: macHelper{helper: scripted, binary: "helper"}, ownPID: 77}, scripted
}

var terminalWindow = platform.ScreenWindow{AppName: "Terminal", AppID: "com.apple.Terminal", PID: 9, Launch: 1700, Number: 4242, Title: "build"}

var terminalApp = platform.WindowApp{PID: 9, BundleID: "com.apple.Terminal"}

func TestTheFrontWindowIsTheExactWindowTheListNames(t *testing.T) {
	windows, scripted := macScreenWindowsOver(map[string]string{
		"resolve": `{"ok":true,"code":"ok","data":{"window":4242,"pid":9,"launch":1700,"app":"Terminal","title":"build","normal":true}}`,
	})
	got, err := windows.ResolveFront(context.Background(), terminalApp)
	if err != nil || got != terminalWindow {
		t.Fatalf("ResolveFront = %+v, %v", got, err)
	}
	if want := "helper screen resolve 9 com.apple.Terminal"; scripted.ran[0] != want {
		t.Fatalf("ran %q, want %q", scripted.ran[0], want)
	}
}

func TestAFrontWindowThatIsNotANormalWindowIsAmbiguous(t *testing.T) {
	windows, _ := macScreenWindowsOver(map[string]string{
		"resolve": `{"ok":true,"code":"ok","data":{"window":4243,"pid":9,"launch":1700,"app":"Terminal","title":"","normal":false}}`,
	})
	if _, err := windows.ResolveFront(context.Background(), terminalApp); !errors.Is(err, platform.ErrTargetAmbiguous) {
		t.Fatalf("ResolveFront = %v; want ambiguous", err)
	}
}

func TestTheFrontWindowRefusesNevermindNoAppAnotherProcessAndAnotherApp(t *testing.T) {
	windows, _ := macScreenWindowsOver(map[string]string{
		"resolve": `{"ok":true,"code":"ok","data":{"window":4242,"pid":10,"launch":1700,"normal":true}}`,
	})
	for _, app := range []platform.WindowApp{{PID: 77}, {}} {
		if _, err := windows.ResolveFront(context.Background(), app); !errors.Is(err, platform.ErrConflict) {
			t.Fatalf("ResolveFront(%+v) = %v", app, err)
		}
	}
	if _, err := windows.ResolveFront(context.Background(), terminalApp); err == nil {
		t.Fatal("a window of another process was taken")
	}
	gone, _ := macScreenWindowsOver(map[string]string{"resolve": `{"ok":false,"code":"target-lost"}`})
	if _, err := gone.ResolveFront(context.Background(), terminalApp); !errors.Is(err, platform.ErrTargetGone) {
		t.Fatalf("ResolveFront of a quit or replaced app = %v", err)
	}
}

func TestACaptureIsOneHelperCallGivenTheAskedTitleOnItsInput(t *testing.T) {
	windows, scripted := macScreenWindowsOver(map[string]string{"capture": `{"ok":true,"code":"ok","data":{"outcome":"written"}}`})
	if err := windows.CaptureWindow(context.Background(), terminalWindow, "/private/x.png"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"helper screen capture 9 1700 4242 /private/x.png"}; !slices.Equal(scripted.ran, want) {
		t.Fatalf("ran %q, want %q", scripted.ran, want)
	}
	if scripted.inputs[0] != "build" || strings.Contains(scripted.ran[0], "build") {
		t.Fatalf("the title went in as %q with arguments %q; want it on the input only", scripted.inputs[0], scripted.ran[0])
	}
}

func TestACaptureRefusalSaysWhyAndNeverReadsAsWritten(t *testing.T) {
	for _, tt := range []struct {
		name   string
		answer string
		want   error
	}{
		{"screen recording refused", `{"ok":false,"code":"denied"}`, platform.ErrDenied},
		{"window gone, hidden or relaunched before or after", `{"ok":false,"code":"target-lost"}`, platform.ErrTargetGone},
		{"title changed before or after", `{"ok":true,"code":"ok","data":{"outcome":"title-changed"}}`, platform.ErrTargetChanged},
		{"helper failed", `{"ok":false,"code":"error"}`, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			windows, _ := macScreenWindowsOver(map[string]string{"capture": tt.answer})
			err := windows.CaptureWindow(context.Background(), terminalWindow, "/private/x.png")
			if err == nil || (tt.want != nil && !errors.Is(err, tt.want)) {
				t.Fatalf("CaptureWindow = %v; want %v", err, tt.want)
			}
			if tt.want == nil && (errors.Is(err, platform.ErrDenied) || errors.Is(err, platform.ErrTargetGone)) {
				t.Fatalf("an unknown failure read as %v", err)
			}
		})
	}
}

func TestACaptureCancelledBeforeItStartsRunsNoHelper(t *testing.T) {
	windows, scripted := macScreenWindowsOver(map[string]string{"capture": `{"ok":true,"code":"ok","data":{"outcome":"written"}}`})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := windows.CaptureWindow(ctx, terminalWindow, "/private/x.png"); !errors.Is(err, context.Canceled) {
		t.Fatalf("CaptureWindow = %v", err)
	}
	if len(scripted.ran) != 0 {
		t.Fatalf("ran %q after the read was cancelled", scripted.ran)
	}
}
