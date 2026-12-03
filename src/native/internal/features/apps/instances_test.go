package apps

import (
	"context"
	"errors"
	"os"
	"path/filepath"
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

// bundles makes an empty bundle folder for each name in a new folder, and returns their paths in order.
func bundles(t *testing.T, names ...string) []string {
	t.Helper()
	root := t.TempDir()
	var paths []string
	for _, name := range names {
		path := filepath.Join(root, name)
		if err := os.Mkdir(path, 0o755); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	return paths
}

func instanceOf(pid int, bundle string) platform.AppProcess {
	return platform.AppProcess{
		PID: pid, Executable: filepath.Join(bundle, "Contents", "MacOS", "app"), Started: "500", AppPath: bundle,
		BundleID: "com.example." + filepath.Base(bundle), BundleFile: "1:" + filepath.Base(bundle),
	}
}

func TestAppInstancesComeFromTheSnapshotByBundle(t *testing.T) {
	paths := bundles(t, "Notes.app", "Mail.app")
	notes, mail := instanceOf(10, paths[0]), instanceOf(11, paths[1])
	incomplete := platform.AppProcess{PID: 12, Executable: notes.Executable, AppPath: paths[0]}
	port := &recordingAppProcesses{running: []platform.AppProcess{notes, mail, incomplete}}
	s := &Services{ports: platform.Ports{AppProcesses: port}, platform: "darwin"}
	got, err := s.AppInstances(App{Name: "Notes", Path: paths[0]})
	if err != nil || !slices.Equal(got, []Instance{notes}) {
		t.Fatalf("AppInstances = %+v, %v; want only the complete Notes instance", got, err)
	}
}

// TestASymlinkedAppMatchesTheBundleItPointsTo: the index may list an app by a link, as macOS does Safari, while the
// system reports the bundle the link points to.
func TestASymlinkedAppMatchesTheBundleItPointsTo(t *testing.T) {
	paths := bundles(t, "Safari.app")
	link := filepath.Join(t.TempDir(), "Safari.app")
	if err := os.Symlink(paths[0], link); err != nil {
		t.Skip("this system cannot make a symbolic link:", err)
	}
	port := &recordingAppProcesses{running: []platform.AppProcess{instanceOf(10, paths[0])}}
	s := &Services{ports: platform.Ports{AppProcesses: port}, platform: "darwin"}
	got, err := s.ForceQuittableApps([]App{{Name: "Safari", Path: link}})
	if err != nil || len(got) != 1 {
		t.Fatalf("ForceQuittableApps = %+v, %v; want the linked Safari", got, err)
	}
}

// TestAppsAreToldApartByTheirBundleOnDisk: two bundles are different apps, whatever their names share.
func TestAppsAreToldApartByTheirBundleOnDisk(t *testing.T) {
	paths := bundles(t, "Editor.app", "Editor Pro.app")
	if sameAppPath(paths[0], paths[1]) || !sameAppPath(paths[0], paths[0]+string(filepath.Separator)) || sameAppPath(paths[0], filepath.Join(paths[0], "missing")) {
		t.Fatal("bundles must match by their identity on disk, and a missing path matches nothing")
	}
}

// TestForceQuittableAppsReadOneSnapshot: the list comes from the same snapshot a force quit checks, taken once.
func TestForceQuittableAppsReadOneSnapshot(t *testing.T) {
	paths := bundles(t, "Mail.app", "Notes.app")
	port := &recordingAppProcesses{running: []platform.AppProcess{instanceOf(10, paths[1])}}
	s := &Services{ports: platform.Ports{AppProcesses: port}, platform: "darwin"}
	got, err := s.ForceQuittableApps([]App{{Name: "Mail", Path: paths[0]}, {Name: "Notes", Path: paths[1]}})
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
	approved := []Instance{instanceOf(10, "/Applications/Notes.app"), instanceOf(11, "/Applications/Mail.app")}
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
