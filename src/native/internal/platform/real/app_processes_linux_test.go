package real

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// TestLinuxInstancesMatchTheResolvedProgramNotTheName: a process named like the app that runs another file is left out.
func TestLinuxInstancesMatchTheResolvedProgramNotTheName(t *testing.T) {
	root, bin := t.TempDir(), t.TempDir()
	program := filepath.Join(bin, "notes")
	if err := os.WriteFile(program, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	resolved, _ := filepath.EvalSymlinks(program)
	writeAppProcess(t, root, "10", resolved, "500", resolved)
	writeAppProcess(t, root, "11", "/opt/impostor/notes", "600", "/opt/impostor/notes")
	writeAppProcess(t, root, "12", resolved, "", resolved)
	p := linuxAppProcesses{root: root, uid: os.Getuid()}
	got, err := p.Instances(context.Background(), platform.AppTarget{Programs: []string{program}})
	if err != nil || len(got) != 1 || got[0] != (platform.AppProcess{PID: 10, Executable: resolved, Started: "500"}) {
		t.Fatalf("Instances = %+v, %v; want only PID 10", got, err)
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

func writeAppProcess(t *testing.T, root, pid, exe, started string, argv ...string) {
	t.Helper()
	dir := filepath.Join(root, pid)
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(exe, filepath.Join(dir, "exe")); err != nil {
		t.Fatal(err)
	}
	stat := pid + " (notes) S 1 1 1 0 -1 0 0 0 0 0 0 0 0 0 20 0 1 0 " + started + " 1000 25\n"
	if started == "" {
		stat = pid + " (notes) S\n"
	}
	if err := os.WriteFile(filepath.Join(dir, "stat"), []byte(stat), 0o644); err != nil {
		t.Fatal(err)
	}
	cmdline := strings.Join(argv, "\x00") + "\x00"
	if err := os.WriteFile(filepath.Join(dir, "cmdline"), []byte(cmdline), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestASharedLauncherMakesForceQuitUnavailable: java runs every Java app, so a Notes.jar entry cannot pick its own.
func TestASharedLauncherMakesForceQuitUnavailable(t *testing.T) {
	p := linuxAppProcesses{root: t.TempDir(), uid: os.Getuid()}
	_, err := p.Instances(context.Background(), platform.AppTarget{Programs: []string{"java"}, Arguments: []string{"-jar", "/opt/notes/Notes.jar"}})
	if !errors.Is(err, platform.ErrUnsupported) || !strings.Contains(err.Error(), "java") {
		t.Fatalf("Instances of a java app = %v; want unavailable, naming java", err)
	}
}

// TestAProgramRunningOtherArgumentsMakesForceQuitUnavailable: a process of the same file started without the entry's
// arguments may be another app, so none is offered.
func TestAProgramRunningOtherArgumentsMakesForceQuitUnavailable(t *testing.T) {
	root, bin := t.TempDir(), t.TempDir()
	program := filepath.Join(bin, "runner")
	if err := os.WriteFile(program, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	resolved, _ := filepath.EvalSymlinks(program)
	writeAppProcess(t, root, "20", resolved, "500", resolved, "--app", "notes")
	writeAppProcess(t, root, "21", resolved, "600", resolved, "--app", "mail")
	p := linuxAppProcesses{root: root, uid: os.Getuid()}
	_, err := p.Instances(context.Background(), platform.AppTarget{Programs: []string{program}, Arguments: []string{"--app", "notes"}})
	if !errors.Is(err, platform.ErrUnsupported) {
		t.Fatalf("Instances = %v; want unavailable when another process runs the program with other arguments", err)
	}
	writeAppProcess(t, root, "22", "/usr/bin/other", "700", "/usr/bin/other")
	if err := os.RemoveAll(filepath.Join(root, "21")); err != nil {
		t.Fatal(err)
	}
	got, err := p.Instances(context.Background(), platform.AppTarget{Programs: []string{program}, Arguments: []string{"--app", "notes"}})
	if err != nil || len(got) != 1 || got[0].PID != 20 {
		t.Fatalf("Instances = %+v, %v; want only PID 20 once every process of the program has the entry's arguments", got, err)
	}
}
