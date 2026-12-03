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

func TestListProcessesReadsTheExecutableAndStartTime(t *testing.T) {
	root := t.TempDir()
	writeProcEntry(t, root, "404", "odd name\n", "100 25 3 1 0 9 0\n")
	dir := filepath.Join(root, "404")
	stat := "404 (odd ) name) S 1 404 404 0 -1 4194304 10 0 0 0 5 2 0 0 20 0 1 0 987654 1000 25\n"
	if err := os.WriteFile(filepath.Join(dir, "stat"), []byte(stat), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/usr/bin/odd", filepath.Join(dir, "exe")); err != nil {
		t.Fatal(err)
	}
	list, err := listProcessesUnder(root, os.Getuid())
	if err != nil || len(list) != 1 {
		t.Fatalf("listProcessesUnder = %+v, %v", list, err)
	}
	if list[0].Executable != "/usr/bin/odd" || list[0].Started != "987654" {
		t.Fatalf("got %+v, want the executable link and the start ticks after the name's last parenthesis", list[0])
	}
}
