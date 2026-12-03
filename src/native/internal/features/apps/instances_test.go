package apps

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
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

func TestLinuxInstancesAskForTheDesktopEntrysProgram(t *testing.T) {
	files := fake.NewFS()
	entry := "/usr/share/applications/notes.desktop"
	if err := files.WriteFile(entry, []byte("[Desktop Entry]\nName=Notes\nExec=env FOO=1 /usr/bin/gnome-notes-application %U\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	port := &recordingAppProcesses{instances: []platform.AppProcess{
		{PID: 10, Executable: "/usr/bin/gnome-notes-application", Started: "500"},
		{PID: 11, Executable: "/usr/bin/gnome-notes-application"},
	}}
	s := &Services{ports: platform.Ports{FS: files, AppProcesses: port}, platform: "linux"}
	got, err := s.AppInstances(App{Name: "Notes", Path: entry})
	if err != nil || len(got) != 1 || got[0].PID != 10 {
		t.Fatalf("AppInstances = %+v, %v; want only the process with a full identity", got, err)
	}
	if want := []string{"/usr/bin/gnome-notes-application"}; len(port.asked) != 1 || !slices.Equal(port.asked[0].Programs, want) || len(port.asked[0].Arguments) != 0 {
		t.Fatalf("asked %+v; want the full program path, not a 15-byte name", port.asked)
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

func TestLinuxTargetCarriesTheLaunchersArguments(t *testing.T) {
	files := fake.NewFS()
	entry := "/usr/share/applications/notes-java.desktop"
	if err := files.WriteFile(entry, []byte("[Desktop Entry]\nName=Notes\nExec=java -jar /opt/notes/Notes.jar %U\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	port := &recordingAppProcesses{}
	s := &Services{ports: platform.Ports{FS: files, AppProcesses: port}, platform: "linux"}
	if _, err := s.AppInstances(App{Name: "Notes", Path: entry}); err != nil {
		t.Fatal(err)
	}
	if got := port.asked[0]; !slices.Equal(got.Programs, []string{"java"}) || !slices.Equal(got.Arguments, []string{"-jar", "/opt/notes/Notes.jar"}) {
		t.Fatalf("asked %+v; want java with its -jar arguments", got)
	}
}
