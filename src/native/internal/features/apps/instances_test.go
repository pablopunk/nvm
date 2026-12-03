package apps

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// recordingAppProcesses answers Running with a fixed snapshot, counts the snapshots taken, records each force quit, and
// answers ErrNotFound for instances listed as gone.
type recordingAppProcesses struct {
	running   []platform.AppProcess
	err       error
	snapshots int
	gone      map[int]bool
	ended     []platform.AppProcess
}

func (r *recordingAppProcesses) Running(context.Context) ([]platform.AppProcess, error) {
	r.snapshots++
	return r.running, r.err
}

func (r *recordingAppProcesses) ForceQuit(_ context.Context, process platform.AppProcess) error {
	if r.gone[process.PID] {
		return platform.ErrNotFound
	}
	r.ended = append(r.ended, process)
	return nil
}

var (
	notesInstance = platform.AppProcess{PID: 10, Executable: "/Applications/Notes.app/Contents/MacOS/Notes", Started: "500", AppPath: "/Applications/Notes.app"}
	mailInstance  = platform.AppProcess{PID: 11, Executable: "/Applications/Mail.app/Contents/MacOS/Mail", Started: "600", AppPath: "/Applications/Mail.app"}
)

func TestAppInstancesComeFromTheSnapshotByBundle(t *testing.T) {
	incomplete := platform.AppProcess{PID: 12, Executable: notesInstance.Executable, AppPath: "/Applications/Notes.app"}
	port := &recordingAppProcesses{running: []platform.AppProcess{notesInstance, mailInstance, incomplete}}
	s := &Services{ports: platform.Ports{AppProcesses: port}, platform: "darwin"}
	got, err := s.AppInstances(App{Name: "Notes", Path: "/applications/notes.app/"})
	if err != nil || !slices.Equal(got, []Instance{notesInstance}) {
		t.Fatalf("AppInstances = %+v, %v; want only the complete Notes instance", got, err)
	}
}

// TestForceQuittableAppsReadOneSnapshot: the list comes from the same snapshot a force quit checks, taken once.
func TestForceQuittableAppsReadOneSnapshot(t *testing.T) {
	port := &recordingAppProcesses{running: []platform.AppProcess{notesInstance}}
	s := &Services{ports: platform.Ports{AppProcesses: port}, platform: "darwin"}
	list := []App{{Name: "Mail", Path: "/Applications/Mail.app"}, {Name: "Notes", Path: "/Applications/Notes.app"}}
	got, err := s.ForceQuittableApps(list)
	if err != nil || len(got) != 1 || got[0].Name != "Notes" || port.snapshots != 1 {
		t.Fatalf("ForceQuittableApps = %+v, %v after %d snapshots; want Notes from one snapshot", got, err, port.snapshots)
	}
}

// TestASystemWithoutAttributionHasNothingToForceQuit: Linux and Windows list no app and refuse every force quit.
func TestASystemWithoutAttributionHasNothingToForceQuit(t *testing.T) {
	port := &recordingAppProcesses{err: platform.ErrUnsupported}
	s := &Services{ports: platform.Ports{AppProcesses: port}, platform: "linux"}
	got, err := s.ForceQuittableApps([]App{{Name: "Notes", Path: "/usr/share/applications/org.gnome.Notes.desktop"}})
	if err != nil || len(got) != 0 {
		t.Fatalf("ForceQuittableApps = %+v, %v; want none", got, err)
	}
	if _, err := s.AppInstances(App{Name: "Notes"}); !errors.Is(err, platform.ErrUnsupported) {
		t.Fatalf("AppInstances = %v; want ErrUnsupported", err)
	}
}

func TestForceQuitEndsEachApprovedInstanceThroughThePort(t *testing.T) {
	approved := []Instance{notesInstance, mailInstance}
	port := &recordingAppProcesses{gone: map[int]bool{11: true}}
	s := &Services{ports: platform.Ports{AppProcesses: port}, platform: "darwin"}
	outcome, err := s.ForceQuitInstances(approved)
	if err != nil || outcome != (QuitOutcome{Found: 2, Killed: 1}) || !slices.Equal(port.ended, approved[:1]) {
		t.Fatalf("ForceQuitInstances = %+v, %v, ended %+v; want only Notes ended", outcome, err, port.ended)
	}
}

func TestForceQuitIsUnavailableWithoutAProcessPort(t *testing.T) {
	s := &Services{platform: "windows"}
	if _, err := s.AppInstances(App{Name: "Notes"}); !errors.Is(err, platform.ErrUnsupported) {
		t.Fatalf("AppInstances = %v; want ErrUnsupported", err)
	}
	if _, err := s.ForceQuitInstances([]Instance{{PID: 10}}); !errors.Is(err, platform.ErrUnsupported) {
		t.Fatalf("ForceQuitInstances = %v; want ErrUnsupported", err)
	}
}
