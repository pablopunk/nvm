package real

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
)

func writeProgramFile(t *testing.T, path, content string) {
	t.Helper()
	staged := path + ".staged"
	if err := os.WriteFile(staged, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(staged, path); err != nil {
		t.Fatal(err)
	}
}

// TestSamePathReplacementOfAProgramOrShimChangesItsIdentityAndBlocksStart: a reinstall that puts another file at the
// approved path, even one of the same size, is refused at start.
func TestSamePathReplacementOfAProgramOrShimChangesItsIdentityAndBlocksStart(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"server", "server.cmd"} {
		path := filepath.Join(dir, name)
		writeProgramFile(t, path, "#!/bin/sh\necho one\n")
		approved, err := identifyProgram(path)
		if err != nil {
			t.Fatal(err)
		}
		again, err := identifyProgram(path)
		if err != nil || !approved.Same(again) {
			t.Fatalf("%s: unchanged file has a new identity: %v", name, err)
		}
		writeProgramFile(t, path, "#!/bin/sh\necho two\n")
		replaced, err := identifyProgram(path)
		if err != nil {
			t.Fatal(err)
		}
		if approved.Same(replaced) || approved.SHA256 == replaced.SHA256 {
			t.Fatalf("%s: replacement kept the identity %+v", name, replaced)
		}
		programs := localPrograms{userPath: fixedUserPath("")}
		if _, err := programs.Start(context.Background(), platform.LocalProgramSpec{Identity: approved}); !errors.Is(err, platform.ErrProgramChanged) {
			t.Fatalf("%s: Start of the replaced program = %v, want ErrProgramChanged", name, err)
		}
	}
}

func TestWindowsShimsNameTheirInterpreter(t *testing.T) {
	env := map[string]string{"ComSpec": `C:\Windows\System32\cmd.exe`, "SystemRoot": `C:\Windows`}
	getenv := func(name string) string { return env[name] }
	if got := windowsShimInterpreterPath("darwin", getenv); got != "" {
		t.Errorf("non-Windows interpreter = %q", got)
	}
	if runtime.GOOS == "windows" {
		if got := windowsShimInterpreterPath("windows", getenv); got != env["ComSpec"] {
			t.Errorf("Windows interpreter = %q", got)
		}
	}
	if !isWindowsShim("x.CMD") || !isWindowsShim("x.bat") || isWindowsShim("x.exe") {
		t.Error("shim detection is wrong")
	}
}

func TestExplicitProgramEnvironmentPassesNothingElseFromTheApp(t *testing.T) {
	app := map[string]string{
		"PATH": "/app/bin", "HOME": "/app/home", "LANG": "en_US.UTF-8", "NVM_SESSION_TOKEN": "app-secret",
		"OPENAI_API_KEY": "app-key", "SystemRoot": `C:\Windows`,
	}
	lookup := func(name string) (string, bool) { value, ok := app[name]; return value, ok }
	env := explicitProgramEnvironment("darwin", lookup, "/login/bin", "/Users/acme", map[string]string{"GITHUB_TOKEN": "bound"})
	want := []string{"GITHUB_TOKEN=bound", "HOME=/Users/acme", "LANG=en_US.UTF-8", "PATH=/login/bin"}
	if strings.Join(env, "\n") != strings.Join(want, "\n") {
		t.Fatalf("environment = %v, want %v", env, want)
	}
	windows := explicitProgramEnvironment("windows", lookup, "", "", nil)
	if !containsEntry(windows, "SystemRoot=C:\\Windows") || !containsEntry(windows, "PATH=/app/bin") || containsEntry(windows, "OPENAI_API_KEY=app-key") {
		t.Fatalf("windows environment = %v", windows)
	}
}

// TestStartedProgramSeesOnlyTheExplicitEnvironment runs env(1) and reads what the child really received.
func TestStartedProgramSeesOnlyTheExplicitEnvironment(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("env(1) is a Unix program")
	}
	t.Setenv("NVM_CANARY_SECRET", "must-not-leak")
	programs := localPrograms{userPath: fixedUserPath("/usr/bin:/bin")}
	identity, err := programs.Identify(context.Background(), "env")
	if err != nil {
		t.Fatal(err)
	}
	program, err := programs.Start(context.Background(), platform.LocalProgramSpec{Identity: identity, Env: map[string]string{"PLAN_VALUE": "1"}})
	if err != nil {
		t.Fatal(err)
	}
	output, err := io.ReadAll(program.Stdout())
	if err != nil {
		t.Fatal(err)
	}
	<-program.Done()
	_ = program.Stop()
	text := string(output)
	if strings.Contains(text, "must-not-leak") || !strings.Contains(text, "PLAN_VALUE=1") || !strings.Contains(text, "PATH=/usr/bin:/bin") {
		t.Fatalf("child environment = %q", text)
	}
}

func TestStopEndsALongRunningProgram(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("cat(1) is a Unix program")
	}
	programs := localPrograms{userPath: fixedUserPath("/usr/bin:/bin")}
	identity, err := programs.Identify(context.Background(), "cat")
	if err != nil {
		t.Fatal(err)
	}
	program, err := programs.Start(context.Background(), platform.LocalProgramSpec{Identity: identity})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(program.Stdin(), "ping\n"); err != nil {
		t.Fatal(err)
	}
	line := make([]byte, 5)
	if _, err := io.ReadFull(program.Stdout(), line); err != nil || string(line) != "ping\n" {
		t.Fatalf("echo = %q, %v", line, err)
	}
	if err := program.Stop(); err != nil {
		t.Fatal(err)
	}
	<-program.Done()
}

func fixedUserPath(path string) *userPathCache {
	cache := newUserPathCache()
	cache.once.Do(func() { cache.value = path })
	return cache
}

func containsEntry(env []string, entry string) bool {
	for _, candidate := range env {
		if candidate == entry {
			return true
		}
	}
	return false
}
