package real

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

const (
	notesBundle  = "/Applications/Notes.app"
	notesProgram = notesBundle + "/Contents/MacOS/Notes"
)

// TestMacRunningUsesTheIdentityTheHelperCaptured: each instance carries the bundle identity the helper read with it,
// and an instance missing any identity field is left out.
func TestMacRunningUsesTheIdentityTheHelperCaptured(t *testing.T) {
	h := fake.NewHelper()
	h.Script("helper", fake.HelperScript{Stdout: []byte(`[` +
		`{"pid":101,"executable":"` + notesProgram + `","started":"1764756000000","app":"` + notesBundle + `","bundleId":"com.apple.Notes","bundleFile":"16777233:42"},` +
		`{"pid":102,"executable":"` + notesProgram + `","started":"1","app":"` + notesBundle + `","bundleId":"","bundleFile":"16777233:42"},` +
		`{"pid":103,"executable":"` + notesProgram + `","started":"1","app":"` + notesBundle + `","bundleId":"com.apple.Notes"}]`)})
	got, err := macAppProcesses{macHelper{helper: h, binary: "helper"}}.Running(context.Background())
	want := []platform.AppProcess{{PID: 101, Executable: notesProgram, Started: "1764756000000", AppPath: notesBundle, BundleID: "com.apple.Notes", BundleFile: "16777233:42"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("Running = %+v, %v; want only the complete instance %+v", got, err, want)
	}
	if args := h.Calls()[0].Args; !slices.Equal(args, []string{"apps", "running"}) {
		t.Fatalf("args = %v", args)
	}
}

// TestMacForceQuitHandsTheWholeIdentityToTheHelper: the helper matches the instance itself, its bundle on disk
// included; nothing signals a number.
func TestMacForceQuitHandsTheWholeIdentityToTheHelper(t *testing.T) {
	h := fake.NewHelper()
	h.Script("helper", fake.HelperScript{}, fake.HelperScript{ExitCode: helperProcessGone})
	m := macAppProcesses{macHelper{helper: h, binary: "helper"}}
	process := platform.AppProcess{PID: 101, Executable: notesProgram, Started: "1764756000000", AppPath: notesBundle, BundleID: "com.apple.Notes", BundleFile: "16777233:42"}
	if err := m.ForceQuit(context.Background(), process); err != nil {
		t.Fatalf("ForceQuit = %v", err)
	}
	want := []string{"apps", "force-quit", "101", notesProgram, process.Started, notesBundle, "com.apple.Notes", "16777233:42"}
	if args := h.Calls()[0].Args; !slices.Equal(args, want) {
		t.Fatalf("args = %v; want %v", args, want)
	}
	if err := m.ForceQuit(context.Background(), process); !errors.Is(err, platform.ErrNotFound) {
		t.Fatalf("ForceQuit of a changed instance = %v; want ErrNotFound", err)
	}
	noBundleFile := process
	noBundleFile.BundleFile = ""
	if err := m.ForceQuit(context.Background(), noBundleFile); !errors.Is(err, platform.ErrNotFound) || len(h.Calls()) != 2 {
		t.Fatalf("an instance without a bundle identity reached the helper: %v", err)
	}
}

// TestNevermindIsNeverOfferedOrEnded: its own process and every instance of its bundle are left out and refused.
func TestNevermindIsNeverOfferedOrEnded(t *testing.T) {
	const nevermind = "/Applications/Nevermind.app"
	self := selfIdentity{pid: 500, bundle: nevermind}
	list := []byte(`[{"pid":500,"executable":"` + nevermind + `/Contents/MacOS/Nevermind","started":"1","app":"` + nevermind + `","bundleId":"design.nevermind","bundleFile":"1:1"},` +
		`{"pid":501,"executable":"` + nevermind + `/Contents/MacOS/Nevermind","started":"2","app":"/applications/nevermind.app","bundleId":"design.nevermind","bundleFile":"1:1"},` +
		`{"pid":101,"executable":"` + notesProgram + `","started":"3","app":"` + notesBundle + `","bundleId":"com.apple.Notes","bundleFile":"1:2"}]`)
	got, err := parseMacAppProcesses(list, self)
	if err != nil || len(got) != 1 || got[0].PID != 101 {
		t.Fatalf("parsed %+v, %v; want only Notes", got, err)
	}
	if !self.owns(platform.AppProcess{PID: 777, AppPath: nevermind}) {
		t.Fatal("another Nevermind instance is not recognized as Nevermind")
	}
	if bundleOf(nevermind+"/Contents/MacOS/Nevermind") != nevermind || bundleOf("/usr/local/bin/nvm") != "" {
		t.Fatal("bundleOf does not find the .app bundle a program sits in")
	}
}
