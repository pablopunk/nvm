//go:build darwin

package real

import (
	"context"
	"errors"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
)

func TestTheMacWindowNumberComesOnlyFromAKeyOfTheWindowsOwnProcess(t *testing.T) {
	if number, ok := macWindowNumber(platform.ScreenWindow{PID: 9, Key: "9:4242"}); !ok || number != "4242" {
		t.Fatalf("macWindowNumber = %q, %v", number, ok)
	}
	for _, key := range []string{"8:4242", "9:", "9:-1", "4242"} {
		if _, ok := macWindowNumber(platform.ScreenWindow{PID: 9, Key: key}); ok {
			t.Fatalf("key %q was accepted", key)
		}
	}
}

func TestTheMacScreenWindowsRefuseNevermindsOwnWindows(t *testing.T) {
	windows := macScreenWindows{ownPID: 77}
	if _, err := windows.Identify(context.Background(), platform.ScreenWindowHint{App: platform.WindowApp{PID: 77}}); !errors.Is(err, platform.ErrConflict) {
		t.Fatalf("Identify(Nevermind) = %v", err)
	}
	if err := windows.CaptureWindow(context.Background(), platform.ScreenWindow{PID: 77, Key: "77:1"}, "/tmp/x.png"); !errors.Is(err, platform.ErrConflict) {
		t.Fatalf("CaptureWindow(Nevermind) = %v", err)
	}
}
