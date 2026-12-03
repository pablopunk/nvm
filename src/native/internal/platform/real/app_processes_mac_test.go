//go:build unix

package real

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// tempBundle makes an empty bundle folder and returns its path and identity on disk.
func tempBundle(t *testing.T, name string) (path, identity string) {
	t.Helper()
	path = filepath.Join(t.TempDir(), name)
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	return path, bundleFileIdentity(path)
}

func TestMacRunningKeepsCompleteInstancesWithTheirBundle(t *testing.T) {
	notes, notesFile := tempBundle(t, "Notes.app")
	program := filepath.Join(notes, "Contents", "MacOS", "Notes")
	h := fake.NewHelper()
	h.Script("helper", fake.HelperScript{Stdout: []byte(`[` +
		`{"pid":101,"executable":"` + program + `","started":"1764756000000","app":"` + notes + `","bundleId":"com.apple.Notes"},` +
		`{"pid":102,"executable":"` + program + `","started":"1","app":"` + notes + `","bundleId":""},` +
		`{"pid":103,"executable":"` + program + `","started":"1","app":"/missing/Gone.app","bundleId":"com.example.gone"}]`)})
	got, err := macAppProcesses{macHelper{helper: h, binary: "helper"}}.Running(context.Background())
	want := []platform.AppProcess{{PID: 101, Executable: program, Started: "1764756000000", AppPath: notes, BundleID: "com.apple.Notes", BundleFile: notesFile}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("Running = %+v, %v; want only the instance with a bundle identifier and a bundle on disk: %+v", got, err, want)
	}
	if args := h.Calls()[0].Args; !slices.Equal(args, []string{"apps", "running"}) {
		t.Fatalf("args = %v", args)
	}
}

// TestMacForceQuitHandsTheWholeIdentityToTheHelper: the helper matches the instance itself, its bundle on disk
// included; nothing signals a number.
func TestMacForceQuitHandsTheWholeIdentityToTheHelper(t *testing.T) {
	notes, notesFile := tempBundle(t, "Notes.app")
	h := fake.NewHelper()
	h.Script("helper", fake.HelperScript{}, fake.HelperScript{ExitCode: helperProcessGone})
	m := macAppProcesses{macHelper{helper: h, binary: "helper"}}
	process := platform.AppProcess{PID: 101, Executable: notes + "/Contents/MacOS/Notes", Started: "1764756000000", AppPath: notes, BundleID: "com.apple.Notes", BundleFile: notesFile}
	if err := m.ForceQuit(context.Background(), process); err != nil {
		t.Fatalf("ForceQuit = %v", err)
	}
	want := []string{"apps", "force-quit", "101", process.Executable, process.Started, notes, "com.apple.Notes", notesFile}
	if args := h.Calls()[0].Args; !slices.Equal(args, want) {
		t.Fatalf("args = %v; want %v", args, want)
	}
	if err := m.ForceQuit(context.Background(), process); !errors.Is(err, platform.ErrNotFound) {
		t.Fatalf("ForceQuit of a changed instance = %v; want ErrNotFound", err)
	}
	noBundleID := process
	noBundleID.BundleID = ""
	if err := m.ForceQuit(context.Background(), noBundleID); !errors.Is(err, platform.ErrNotFound) || len(h.Calls()) != 2 {
		t.Fatalf("an instance without a bundle identifier reached the helper: %v", err)
	}
}

// TestNevermindIsNeverOfferedOrEnded: its own process and every instance of its bundle are left out and refused.
func TestNevermindIsNeverOfferedOrEnded(t *testing.T) {
	nevermind, _ := tempBundle(t, "Nevermind.app")
	notes, _ := tempBundle(t, "Notes.app")
	self := selfIdentity{pid: 500, bundle: nevermind}
	list := []byte(`[{"pid":500,"executable":"` + nevermind + `/Contents/MacOS/Nevermind","started":"1","app":"` + nevermind + `","bundleId":"design.nevermind"},` +
		`{"pid":501,"executable":"` + nevermind + `/Contents/MacOS/Nevermind","started":"2","app":"` + nevermind + `","bundleId":"design.nevermind"},` +
		`{"pid":101,"executable":"` + notes + `/Contents/MacOS/Notes","started":"3","app":"` + notes + `","bundleId":"com.apple.Notes"}]`)
	got, err := parseMacAppProcesses(list, self)
	if err != nil || len(got) != 1 || got[0].PID != 101 {
		t.Fatalf("parsed %+v, %v; want only Notes", got, err)
	}
	if !self.owns(platform.AppProcess{PID: 777, AppPath: nevermind}) {
		t.Fatal("another Nevermind instance is not recognized as Nevermind")
	}
	if bundleOf("/Applications/Nevermind.app/Contents/MacOS/Nevermind") != "/Applications/Nevermind.app" || bundleOf("/usr/local/bin/nvm") != "" {
		t.Fatal("bundleOf does not find the .app bundle a program sits in")
	}
}
