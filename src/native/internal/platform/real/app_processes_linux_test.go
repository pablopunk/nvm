package real

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// writeScopedProcess writes a procfs-style entry for a process with program exe, start ticks started and cgroup unit.
func writeScopedProcess(t *testing.T, root, pid, exe, started, unit string) {
	t.Helper()
	dir := filepath.Join(root, pid)
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(exe, filepath.Join(dir, "exe")); err != nil {
		t.Fatal(err)
	}
	stat := pid + " (app) S 1 1 1 0 -1 0 0 0 0 0 0 0 0 0 20 0 1 0 " + started + " 1000 25\n"
	if err := os.WriteFile(filepath.Join(dir, "stat"), []byte(stat), 0o644); err != nil {
		t.Fatal(err)
	}
	cgroup := "0::/user.slice/user@1000.service/app.slice/" + unit + "\n"
	if err := os.WriteFile(filepath.Join(dir, "cgroup"), []byte(cgroup), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestTwoEntriesWithTheSameProgramAreToldApartByTheirScope: the same java runs both apps; only the scope says which.
func TestTwoEntriesWithTheSameProgramAreToldApartByTheirScope(t *testing.T) {
	root := t.TempDir()
	writeScopedProcess(t, root, "10", "/usr/bin/java", "500", "app-gnome-org.example.Notes-1.scope")
	writeScopedProcess(t, root, "11", "/usr/bin/java", "600", "app-gnome-org.example.Mail-2.scope")
	p := linuxAppProcesses{root: root, uid: os.Getuid()}
	got, err := p.Instances(context.Background(), platform.AppTarget{DesktopID: "org.example.Notes"})
	if err != nil || len(got) != 1 || got[0] != (platform.AppProcess{PID: 10, Executable: "/usr/bin/java", Started: "500"}) {
		t.Fatalf("Instances = %+v, %v; want only the Notes scope's process", got, err)
	}
}

// TestAProcessWithNoAppScopeIsNeverOffered: a program started from a terminal has no app scope, so force quit is
// unavailable rather than guessing.
func TestAProcessWithNoAppScopeIsNeverOffered(t *testing.T) {
	root := t.TempDir()
	writeScopedProcess(t, root, "20", "/usr/bin/notes", "500", "session-2.scope")
	p := linuxAppProcesses{root: root, uid: os.Getuid()}
	if _, err := p.Instances(context.Background(), platform.AppTarget{DesktopID: "org.example.Notes"}); !errors.Is(err, platform.ErrUnsupported) {
		t.Fatalf("Instances = %v; want unavailable without an app scope", err)
	}
}

// TestADesktopIDPrefixIsNotTheApp: org.foo and org.foo.bar are different apps.
func TestADesktopIDPrefixIsNotTheApp(t *testing.T) {
	root := t.TempDir()
	writeScopedProcess(t, root, "30", "/usr/bin/foo", "500", "app-gnome-org.foo.bar-3.scope")
	writeScopedProcess(t, root, "31", "/usr/bin/foo", "600", "app-gnome-org.foo-4.scope")
	p := linuxAppProcesses{root: root, uid: os.Getuid()}
	got, err := p.Instances(context.Background(), platform.AppTarget{DesktopID: "org.foo"})
	if err != nil || len(got) != 1 || got[0].PID != 31 {
		t.Fatalf("Instances of org.foo = %+v, %v; want only PID 31", got, err)
	}
}

// TestLinuxForceQuitRefusesAProcessThatChanged: the pidfd names whatever runs now, so its identity is checked first.
func TestLinuxForceQuitRefusesAProcessThatChanged(t *testing.T) {
	p := linuxAppProcesses{root: "/proc", uid: os.Getuid()}
	self, ok := p.identity(os.Getpid())
	if !ok {
		t.Skip("this system does not expose the test's own identity")
	}
	stale := self
	stale.PID = os.Getppid()
	if err := p.ForceQuit(context.Background(), stale); !errors.Is(err, platform.ErrNotFound) && !errors.Is(err, platform.ErrUnsupported) {
		t.Fatalf("ForceQuit of a stale identity = %v; want a refusal and no signal", err)
	}
	if err := p.ForceQuit(context.Background(), self); !errors.Is(err, platform.ErrNotFound) {
		t.Fatalf("ForceQuit of Nevermind itself = %v; want a refusal", err)
	}
}
