package real

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

const notesProgram = "/Applications/Notes.app/Contents/MacOS/Notes"

func TestMacRunningKeepsCompleteInstancesWithTheirBundle(t *testing.T) {
	h := fake.NewHelper()
	h.Script("helper", fake.HelperScript{Stdout: []byte(`[{"pid":101,"executable":"` + notesProgram + `","started":"1764756000000","app":"/Applications/Notes.app","bundleId":"com.apple.Notes"},` +
		`{"pid":102,"executable":"","started":"1","app":"/Applications/Mail.app"}]`)})
	got, err := macAppProcesses{macHelper{helper: h, binary: "helper"}}.Running(context.Background())
	want := []platform.AppProcess{{PID: 101, Executable: notesProgram, Started: "1764756000000", AppPath: "/Applications/Notes.app", BundleID: "com.apple.Notes"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("Running = %+v, %v; want %+v", got, err, want)
	}
	if args := h.Calls()[0].Args; !slices.Equal(args, []string{"apps", "running"}) {
		t.Fatalf("args = %v", args)
	}
}

// TestMacForceQuitHandsTheWholeIdentityToTheHelper: the helper matches the instance itself; nothing signals a number.
func TestMacForceQuitHandsTheWholeIdentityToTheHelper(t *testing.T) {
	h := fake.NewHelper()
	h.Script("helper", fake.HelperScript{}, fake.HelperScript{ExitCode: helperProcessGone})
	m := macAppProcesses{macHelper{helper: h, binary: "helper"}}
	process := platform.AppProcess{PID: 101, Executable: notesProgram, Started: "1764756000000", AppPath: "/Applications/Notes.app", BundleID: "com.apple.Notes"}
	if err := m.ForceQuit(context.Background(), process); err != nil {
		t.Fatalf("ForceQuit = %v", err)
	}
	if args := h.Calls()[0].Args; !slices.Equal(args, []string{"apps", "force-quit", "101", process.Executable, process.Started, process.AppPath, process.BundleID}) {
		t.Fatalf("args = %v", args)
	}
	if err := m.ForceQuit(context.Background(), process); !errors.Is(err, platform.ErrNotFound) {
		t.Fatalf("ForceQuit of a changed instance = %v; want ErrNotFound", err)
	}
	if err := m.ForceQuit(context.Background(), platform.AppProcess{PID: 101}); !errors.Is(err, platform.ErrNotFound) || len(h.Calls()) != 2 {
		t.Fatalf("an incomplete identity reached the helper: %v", err)
	}
}

// TestNevermindIsNeverOfferedOrEnded: its own process and every instance of its bundle are left out and refused.
func TestNevermindIsNeverOfferedOrEnded(t *testing.T) {
	self := selfIdentity{pid: 500, bundle: "/Applications/Nevermind.app"}
	list := []byte(`[{"pid":500,"executable":"/Applications/Nevermind.app/Contents/MacOS/Nevermind","started":"1","app":"/Applications/Nevermind.app"},` +
		`{"pid":501,"executable":"/Applications/Nevermind.app/Contents/MacOS/Nevermind","started":"2","app":"/applications/nevermind.app"},` +
		`{"pid":101,"executable":"` + notesProgram + `","started":"3","app":"/Applications/Notes.app"}]`)
	got, err := parseMacAppProcesses(list, self)
	if err != nil || len(got) != 1 || got[0].PID != 101 {
		t.Fatalf("parsed %+v, %v; want only Notes", got, err)
	}
	if !self.owns(platform.AppProcess{PID: 777, AppPath: "/Applications/Nevermind.app"}) {
		t.Fatal("another Nevermind instance is not recognized as Nevermind")
	}
	if bundleOf("/Applications/Nevermind.app/Contents/MacOS/Nevermind") != "/Applications/Nevermind.app" || bundleOf("/usr/local/bin/nvm") != "" {
		t.Fatal("bundleOf does not find the .app bundle a program sits in")
	}
}
