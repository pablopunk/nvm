package real

import (
	"os"
	"path/filepath"
	"testing"
)

func TestListProcessesReadsOwnedProcessEntries(t *testing.T) {
	root := t.TempDir()
	writeProcEntry(t, root, "101", "nvm\n", "100 25 3 1 0 9 0\n")
	writeProcEntry(t, root, "self", "self\n", "100 25 3 1 0 9 0\n")
	if err := os.WriteFile(filepath.Join(root, "202"), []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}

	list, err := listProcessesUnder(root, os.Getuid())
	if err != nil {
		t.Fatalf("listProcessesUnder: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("got %d processes, want 1: %+v", len(list), list)
	}
	got := list[0]
	wantKB := int64(25 * os.Getpagesize() / 1024)
	if got.PID != 101 || got.Name != "nvm" || got.ResidentKB != wantKB {
		t.Fatalf("got %+v, want PID 101, name nvm, %d KB", got, wantKB)
	}
}

func TestListProcessesSkipsProcessesOfOtherUsers(t *testing.T) {
	root := t.TempDir()
	writeProcEntry(t, root, "303", "other\n", "100 10 3 1 0 9 0\n")

	list, err := listProcessesUnder(root, os.Getuid()+1)
	if err != nil {
		t.Fatalf("listProcessesUnder: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("got %+v, want no processes of another uid", list)
	}
}

// writeProcEntry creates a procfs-style directory with comm and statm files.
func writeProcEntry(t *testing.T, root, name, comm, statm string) {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "comm"), []byte(comm), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "statm"), []byte(statm), 0o644); err != nil {
		t.Fatal(err)
	}
}

// The control group is read from the hierarchy systemd manages: the unified line on unified and hybrid systems, else
// the named systemd line, and never another controller's line, even one whose path ends in an app scope.
func TestTheControlGroupComesFromTheHierarchySystemdManages(t *testing.T) {
	const app = "/user.slice/user-1000.slice/user@1000.service/app.slice/app-gnome-org.gnome.TextEditor-4242.scope"
	for name, c := range map[string]struct{ groups, want string }{
		"unified":            {"0::" + app + "\n", app},
		"nested in the unit": {"0::" + app + "/workers\n", app + "/workers"},
		"hybrid":             {"12:cpu,cpuacct:/user.slice\n1:name=systemd:" + app + "\n0::" + app + "\n", app},
		"conflicting":        {"1:name=systemd:/user.slice/session-2.scope\n0::" + app + "\n", app},
		"v1 only":            {"4:memory:/user.slice\n1:name=systemd:" + app + "\n", app},
		"another controller": {"5:cpu:/app.slice/app-gnome-org.gnome.TextEditor-4242.scope\n1:name=systemd:/user.slice/session-2.scope\n", "/user.slice/session-2.scope"},
		"no systemd":         {"5:cpu:/app.slice/app-gnome-org.gnome.TextEditor-4242.scope\n", ""},
	} {
		if got := systemdControlGroup(c.groups); got != c.want {
			t.Errorf("%s: control group = %q, want %q", name, got, c.want)
		}
	}
}

// The process table carries each process's control group, read from its cgroup file.
func TestListProcessesReadsTheControlGroup(t *testing.T) {
	root := t.TempDir()
	writeProcEntry(t, root, "101", "editor\n", "100 25 3 1 0 9 0\n")
	const group = "/user.slice/user@1000.service/app.slice/app-nevermind-org.example.Editor-7.scope"
	if err := os.WriteFile(filepath.Join(root, "101", "cgroup"), []byte("0::"+group+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	list, err := listProcessesUnder(root, os.Getuid())
	if err != nil || len(list) != 1 || list[0].ControlGroup != group {
		t.Fatalf("list = %+v, err = %v; want the control group %s", list, err, group)
	}
}
