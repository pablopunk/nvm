package apps

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// recordingAppProcesses answers Instances with a fixed list, records the target it was asked about and each force quit,
// and answers ErrNotFound for processes listed as gone.
type recordingAppProcesses struct {
	instances []platform.AppProcess
	gone      map[int]bool
	asked     []platform.AppTarget
	ended     []platform.AppProcess
}

func (r *recordingAppProcesses) Instances(_ context.Context, app platform.AppTarget) ([]platform.AppProcess, error) {
	r.asked = append(r.asked, app)
	return r.instances, nil
}

func (r *recordingAppProcesses) ForceQuit(_ context.Context, process platform.AppProcess) error {
	if r.gone[process.PID] {
		return platform.ErrNotFound
	}
	r.ended = append(r.ended, process)
	return nil
}

func TestLinuxInstancesAskByTheDesktopFileID(t *testing.T) {
	port := &recordingAppProcesses{instances: []platform.AppProcess{
		{PID: 10, Executable: "/usr/bin/gnome-notes", Started: "500"},
		{PID: 11, Executable: "/usr/bin/gnome-notes"},
	}}
	s := &Services{ports: platform.Ports{AppProcesses: port}, platform: "linux"}
	got, err := s.AppInstances(App{Name: "Notes", Path: "/usr/share/applications/org.gnome.Notes.desktop"})
	if err != nil || len(got) != 1 || got[0].PID != 10 {
		t.Fatalf("AppInstances = %+v, %v; want only the process with a full identity", got, err)
	}
	if len(port.asked) != 1 || port.asked[0].DesktopID != "org.gnome.Notes" {
		t.Fatalf("asked %+v; want the desktop file ID", port.asked)
	}
}

func TestDesktopFileIDFollowsTheSpecification(t *testing.T) {
	cases := map[string]string{
		"/usr/share/applications/org.gnome.Notes.desktop":             "org.gnome.Notes",
		"/home/a/.local/share/applications/kde4/kate.desktop":         "kde4-kate",
		"/var/lib/flatpak/exports/share/applications/org.foo.desktop": "org.foo",
		"/Applications/Notes.app":                                     "",
		"/opt/notes/notes.desktop":                                    "",
	}
	for path, want := range cases {
		if got := DesktopFileID(path); got != want {
			t.Errorf("DesktopFileID(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestForceQuitEndsEachApprovedProcessThroughThePort(t *testing.T) {
	approved := []Instance{{PID: 10, Executable: "/usr/bin/notes", Started: "500"}, {PID: 11, Executable: "/usr/bin/notes", Started: "600"}}
	port := &recordingAppProcesses{gone: map[int]bool{11: true}}
	s := &Services{ports: platform.Ports{AppProcesses: port}, platform: "linux"}
	outcome, err := s.ForceQuitInstances(approved)
	if err != nil || outcome != (QuitOutcome{Found: 2, Killed: 1}) || !slices.Equal(port.ended, approved[:1]) {
		t.Fatalf("ForceQuitInstances = %+v, %v, ended %+v; want only PID 10 ended", outcome, err, port.ended)
	}
}

func TestForceQuitIsUnavailableWithoutAProcessHandle(t *testing.T) {
	s := &Services{platform: "windows"}
	if _, err := s.AppInstances(App{Name: "Notes"}); !errors.Is(err, platform.ErrUnsupported) {
		t.Fatalf("AppInstances = %v; want ErrUnsupported", err)
	}
	if _, err := s.ForceQuitInstances([]Instance{{PID: 10}}); !errors.Is(err, platform.ErrUnsupported) {
		t.Fatalf("ForceQuitInstances = %v; want ErrUnsupported", err)
	}
}
