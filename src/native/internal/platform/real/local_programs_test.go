package real

import (
	"bufio"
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

func unixLookPath(name string) (string, error) {
	return commandPath(name, []string{"PATH=/usr/bin:/bin"})
}

func testPrograms() localPrograms {
	return localPrograms{userPath: fixedUserPath("/usr/bin:/bin")}
}

// TestSamePathReplacementOfAProgramOrShimChangesItsIdentityAndBlocksStart: a reinstall that puts another file at the
// approved path, even one of the same size, is refused at start.
func TestSamePathReplacementOfAProgramOrShimChangesItsIdentityAndBlocksStart(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"server", "server.cmd"} {
		path := filepath.Join(dir, name)
		writeProgramFile(t, path, "@rem one\n")
		approved, err := identifyProgram(context.Background(), path, unixLookPath)
		if err != nil {
			t.Fatal(err)
		}
		again, err := identifyProgram(context.Background(), path, unixLookPath)
		if err != nil || !approved.Same(again) {
			t.Fatalf("%s: unchanged file has a new identity: %v", name, err)
		}
		writeProgramFile(t, path, "@rem two\n")
		replaced, err := identifyProgram(context.Background(), path, unixLookPath)
		if err != nil {
			t.Fatal(err)
		}
		if approved.Same(replaced) || approved.SHA256 == replaced.SHA256 {
			t.Fatalf("%s: replacement kept the identity %+v", name, replaced)
		}
		if _, err := testPrograms().Start(context.Background(), platform.LocalProgramSpec{Identity: approved}); !errors.Is(err, platform.ErrProgramChanged) {
			t.Fatalf("%s: Start of the replaced program = %v, want ErrProgramChanged", name, err)
		}
	}
}

// TestReplacingAScriptInterpreterBlocksStart: a #! script is fingerprinted with its interpreter, so replacing the
// interpreter alone changes the identity.
func TestReplacingAScriptInterpreterBlocksStart(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("#! scripts are a Unix feature")
	}
	dir := t.TempDir()
	shell, err := os.ReadFile("/bin/sh")
	if err != nil {
		t.Fatal(err)
	}
	interpreter := filepath.Join(dir, "interp")
	writeProgramFile(t, interpreter, string(shell))
	script := filepath.Join(dir, "server")
	writeProgramFile(t, script, "#!"+interpreter+"\ncat\n")
	approved, err := identifyProgram(context.Background(), script, unixLookPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(approved.Interpreters) != 1 || approved.Interpreters[0].SHA256 == "" {
		t.Fatalf("interpreters = %+v", approved.Interpreters)
	}
	writeProgramFile(t, interpreter, string(shell)+"\n")
	if _, err := testPrograms().Start(context.Background(), platform.LocalProgramSpec{Identity: approved}); !errors.Is(err, platform.ErrProgramChanged) {
		t.Fatalf("Start after the interpreter changed = %v, want ErrProgramChanged", err)
	}
}

func TestEnvShebangsNameEnvAndTheResolvedInterpreter(t *testing.T) {
	cases := map[string][2]string{
		"#!/bin/sh\n":                       {"/bin/sh", ""},
		"#!/usr/bin/env node\n":             {"/usr/bin/env", "node"},
		"#!/usr/bin/env -S node --flag\r\n": {"/usr/bin/env", "node"},
		"#!/usr/bin/env A=1 python3\n":      {"/usr/bin/env", "python3"},
	}
	for head, want := range cases {
		interpreter, target, ok := parseShebang([]byte(head))
		if !ok || interpreter != want[0] || target != want[1] {
			t.Errorf("parseShebang(%q) = %q, %q, %v", head, interpreter, target, ok)
		}
	}
	if _, _, ok := parseShebang([]byte("\x7fELF")); ok {
		t.Error("a binary was read as a script")
	}
	if runtime.GOOS == "windows" {
		return
	}
	script := filepath.Join(t.TempDir(), "server")
	writeProgramFile(t, script, "#!/usr/bin/env sh\ncat\n")
	identity, err := identifyProgram(context.Background(), script, unixLookPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(identity.Interpreters) != 2 || identity.Interpreters[1].SHA256 == "" {
		t.Fatalf("interpreters = %+v, want env and the resolved sh", identity.Interpreters)
	}
}

func TestWindowsShimsRunThroughTheCheckedInterpreter(t *testing.T) {
	if runtime.GOOS != "windows" {
		if got := windowsShimInterpreterPath(runtime.GOOS, func(string) string { return `C:\Windows\System32\cmd.exe` }); got != "" {
			t.Fatalf("non-Windows interpreter = %q", got)
		}
		t.Skip("shims run on Windows")
	}
	shim := filepath.Join(t.TempDir(), "server.cmd")
	writeProgramFile(t, shim, "@echo off\r\necho shim-%~1\r\n")
	programs := localPrograms{userPath: fixedUserPath("")}
	identity, err := programs.Identify(context.Background(), shim, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(identity.Interpreters) != 1 || !strings.EqualFold(filepath.Base(identity.Interpreters[0].Path), "cmd.exe") {
		t.Fatalf("interpreters = %+v, want cmd.exe", identity.Interpreters)
	}
	program, err := programs.Start(context.Background(), platform.LocalProgramSpec{Identity: identity, Args: []string{"hello world"}})
	if err != nil {
		t.Fatal(err)
	}
	defer program.Stop()
	output, err := io.ReadAll(program.Stdout())
	if err != nil || strings.TrimSpace(string(output)) != "shim-hello world" {
		t.Fatalf("shim output = %q, %v", output, err)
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
	programs := testPrograms()
	identity, err := programs.Identify(context.Background(), "env", nil)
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
	_ = program.Stop()
	text := string(output)
	if strings.Contains(text, "must-not-leak") || !strings.Contains(text, "PLAN_VALUE=1") || !strings.Contains(text, "PATH=/usr/bin:/bin") {
		t.Fatalf("child environment = %q", text)
	}
}

func TestLoginPathLookupRunsWithAMinimalEnvironment(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no login shell PATH")
	}
	shell := filepath.Join(t.TempDir(), "login-shell")
	writeProgramFile(t, shell, "#!/bin/sh\nprintf '%s%s|%s%s' '"+userPathDelimiter+"' \"$HOME\" \"$NVM_CANARY_SECRET\" '"+userPathDelimiter+"'\n")
	t.Setenv("SHELL", shell)
	t.Setenv("HOME", "/home/acme")
	t.Setenv("NVM_CANARY_SECRET", "must-not-leak")
	if got := newMinimalUserPathCache().get(context.Background()); got != "/home/acme|" {
		t.Fatalf("login shell saw %q, want HOME only", got)
	}
}

func readLine(t *testing.T, reader *bufio.Reader) string {
	t.Helper()
	line, err := reader.ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(line)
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

// TestCredentialBearingStartsNeedAnEnforcedIdentity: only a program the OS runs from its checked handle may start
// when the caller requires it; a script never does, and on macOS and Windows nothing does.
func TestCredentialBearingStartsNeedAnEnforcedIdentity(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows runs nothing from a handle; covered by runsFromHandle")
	}
	script := filepath.Join(t.TempDir(), "server")
	writeProgramFile(t, script, "#!/bin/sh\ncat\n")
	programs := testPrograms()
	scriptIdentity, err := programs.Identify(context.Background(), script, nil)
	if err != nil {
		t.Fatal(err)
	}
	if programs.EnforcesIdentity(scriptIdentity) {
		t.Fatal("a script was reported as run from its handle")
	}
	if _, err := programs.Start(context.Background(), platform.LocalProgramSpec{Identity: scriptIdentity, RequireEnforcedIdentity: true}); !errors.Is(err, platform.ErrIdentityNotEnforceable) {
		t.Fatalf("credential-bearing script start = %v, want ErrIdentityNotEnforceable", err)
	}
	native, err := programs.Identify(context.Background(), "cat", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := programs.EnforcesIdentity(native), runtime.GOOS == "linux"; got != want {
		t.Fatalf("EnforcesIdentity(cat) = %v on %s, want %v", got, runtime.GOOS, want)
	}
}

// TestEnvShebangsResolveWithTheLaunchPath: "#!/usr/bin/env X" is resolved on the PATH the program will get, including
// a PATH the plan sets.
func TestEnvShebangsResolveWithTheLaunchPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("#! scripts are a Unix feature")
	}
	dir := t.TempDir()
	shell, err := os.ReadFile("/bin/sh")
	if err != nil {
		t.Fatal(err)
	}
	writeProgramFile(t, filepath.Join(dir, "myinterp"), string(shell))
	script := filepath.Join(dir, "server")
	writeProgramFile(t, script, "#!/usr/bin/env myinterp\ncat\n")
	programs := testPrograms()
	if _, err := programs.Identify(context.Background(), script, nil); err == nil {
		t.Fatal("myinterp resolved without the plan's PATH")
	}
	identity, err := programs.Identify(context.Background(), script, map[string]string{"PATH": dir})
	if err != nil {
		t.Fatal(err)
	}
	if last := identity.Interpreters[len(identity.Interpreters)-1]; !strings.HasSuffix(last.Path, "myinterp") {
		t.Fatalf("interpreters = %+v, want the plan PATH's myinterp", identity.Interpreters)
	}
}

type recordingGate struct {
	refuse  error
	entered int
}

func (g *recordingGate) Enter() (func(), error) {
	g.entered++
	if g.refuse != nil {
		return nil, g.refuse
	}
	return func() {}, nil
}

func TestARefusingGateCreatesNoProcess(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("cat(1) is a Unix program")
	}
	programs := testPrograms()
	identity, err := programs.Identify(context.Background(), "cat", nil)
	if err != nil {
		t.Fatal(err)
	}
	retired := errors.New("retired")
	gate := &recordingGate{refuse: retired}
	if _, err := programs.Start(context.Background(), platform.LocalProgramSpec{Identity: identity, Gate: gate}); !errors.Is(err, retired) || gate.entered != 1 {
		t.Fatalf("Start through a refusing gate = %v after %d entries", err, gate.entered)
	}
}
