package apps

import (
	"slices"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// psListing is a macOS process listing: Notes, a second app whose program shares the name Notes, and a shell.
const psListing = "  101 Thu Dec  3 10:00:00 2026     /Applications/Notes.app/Contents/MacOS/Notes\n" +
	"  202 Thu Dec  3 10:05:00 2026     /Applications/Other Notes.app/Contents/MacOS/Notes\n" +
	"  303 Thu Dec  3 09:00:00 2026     /bin/zsh\n"

func TestMacInstancesAreTheBundlesProcessesOnly(t *testing.T) {
	helper := fake.NewHelper()
	helper.Script(psBinary, fake.HelperScript{Stdout: []byte(psListing)})
	got, err := macServices(helper).AppInstances(App{Name: "Notes", Path: notesBundle})
	want := []Instance{{PID: 101, Executable: notesBundle + "/Contents/MacOS/Notes", Started: "Thu Dec 3 10:00:00 2026"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("AppInstances = %+v, %v; want only the process inside the Notes bundle %+v", got, err, want)
	}
}

func TestMacProcessLineKeepsSpacesInTheProgramPath(t *testing.T) {
	got, ok := parseMacProcessLine("202 Thu Dec  3 10:05:00 2026 /Applications/Other  Notes.app/Contents/MacOS/Notes ")
	if !ok || got.PID != 202 || got.Executable != "/Applications/Other  Notes.app/Contents/MacOS/Notes" {
		t.Fatalf("parsed %+v, %v", got, ok)
	}
	if _, ok := parseMacProcessLine("garbage"); ok {
		t.Fatal("a line without a start time and a path was read as a process")
	}
}

// TestForceQuitKillsOnlyTheApprovedInstanceByPID: another app with the same program name keeps running.
func TestForceQuitKillsOnlyTheApprovedInstanceByPID(t *testing.T) {
	helper := fake.NewHelper()
	helper.Script(psBinary, fake.HelperScript{Stdout: []byte(psListing)})
	helper.Script(killBinary, fake.HelperScript{})
	approved := Instance{PID: 101, Executable: notesBundle + "/Contents/MacOS/Notes", Started: "Thu Dec 3 10:00:00 2026"}
	outcome, err := macServices(helper).ForceQuitInstances([]Instance{approved})
	if err != nil || outcome != (QuitOutcome{Found: 1, Killed: 1}) {
		t.Fatalf("ForceQuitInstances = %+v, %v; want one kill", outcome, err)
	}
	calls := helper.Calls()
	last := calls[len(calls)-1]
	if last.Binary != killBinary || !slices.Equal(last.Args, []string{"-KILL", "101"}) {
		t.Fatalf("last call = %+v; want kill -KILL 101 and nothing by name", last)
	}
}

// TestForceQuitLeavesAReusedPIDAlone: a process that took the approved ID later is not the approved one.
func TestForceQuitLeavesAReusedPIDAlone(t *testing.T) {
	helper := fake.NewHelper()
	helper.Script(psBinary, fake.HelperScript{Stdout: []byte("  101 Thu Dec  3 11:00:00 2026 /Applications/Notes.app/Contents/MacOS/Notes\n")})
	approved := Instance{PID: 101, Executable: notesBundle + "/Contents/MacOS/Notes", Started: "Thu Dec 3 10:00:00 2026"}
	outcome, err := macServices(helper).ForceQuitInstances([]Instance{approved})
	if err != nil || outcome != (QuitOutcome{Found: 1}) {
		t.Fatalf("ForceQuitInstances = %+v, %v; want nothing killed", outcome, err)
	}
	for _, call := range helper.Calls() {
		if call.Binary == killBinary {
			t.Fatalf("a reused PID was signalled: %+v", call)
		}
	}
}

func TestLinuxForceQuitSignalsOnlyLiveApprovedInstances(t *testing.T) {
	procs := fake.NewProcesses(
		platform.Process{PID: 10, Name: "notes", Executable: "/usr/bin/notes", Started: "500"},
		platform.Process{PID: 11, Name: "notes", Executable: "/opt/other/notes", Started: "600"},
	)
	s := &Services{Quitter: &Quitter{Processes: procs, Self: 999}, platform: "linux"}
	approved := []Instance{{PID: 10, Executable: "/usr/bin/notes", Started: "500"}, {PID: 11, Executable: "/opt/other/notes", Started: "601"}}
	outcome, err := s.ForceQuitInstances(approved)
	if err != nil || outcome != (QuitOutcome{Found: 2, Killed: 1}) {
		t.Fatalf("ForceQuitInstances = %+v, %v; want only PID 10 killed", outcome, err)
	}
	if want := []fake.SignalCall{{PID: 10, Signal: platform.SignalKill}}; !slices.Equal(procs.Signals(), want) {
		t.Fatalf("signals = %+v, want %+v", procs.Signals(), want)
	}
}
