package apps

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// The editor app the Linux quit tests install: its desktop entry, and the control group a GNOME launch puts it in.
const (
	editorEntry = "/usr/share/applications/org.example.editor-app.desktop"
	editorUnit  = `/user.slice/user@1000.service/app.slice/app-gnome-org.example.editor\x2dapp-4242.scope`
	// otherUnit is the launch unit of another app, and sessionUnit the login session a terminal's processes run in.
	otherUnit   = "/user.slice/user@1000.service/app.slice/app-gnome-org.example.Builder-77.scope"
	sessionUnit = "/user.slice/user-1000.slice/session-2.scope"
)

// linuxEntryServices are Linux app services over an installed editor: a desktop entry whose Exec line is exec, and the
// shared Java runtime with a symlink to it, which Exec lines may name.
func linuxEntryServices(t *testing.T, quitter *Quitter, exec string) *Services {
	t.Helper()
	files := fake.NewFS()
	for _, dir := range []string{"/usr/share/applications", "/usr/lib/jvm/bin", "/opt/editor/bin", "/usr/bin"} {
		if err := files.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, program := range []string{"/usr/lib/jvm/bin/java", "/usr/bin/editor"} {
		if err := files.WriteFile(program, []byte("program"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := files.Symlink("/usr/lib/jvm/bin/java", "/opt/editor/bin/editor-runtime"); err != nil {
		t.Fatal(err)
	}
	entry := "[Desktop Entry]\nType=Application\nName=Editor\n" + exec + "\n"
	if err := files.WriteFile(editorEntry, []byte(entry), 0o644); err != nil {
		t.Fatal(err)
	}
	return &Services{ports: platform.Ports{FS: files}, platform: "linux", Quitter: quitter}
}

// quitEditor quits the editor over a process table of processes, on a quitter whose processes exit at SIGTERM.
func quitEditor(t *testing.T, exec string, processes ...platform.Process) (*fake.Processes, QuitOutcome, error) {
	t.Helper()
	procs := fake.NewProcesses(processes...)
	quitter := &Quitter{Processes: procs, Clock: fake.NewClock(), Self: 999, Grace: time.Second, Poll: 250 * time.Millisecond}
	out, err := linuxEntryServices(t, quitter, exec).QuitApp(App{Name: "Editor", Path: editorEntry})
	return procs, out, err
}

// Three JVMs of the user: the editor's, in its launch unit; a build, in another app's unit; and a server started from a
// terminal. Quit signals only the editor's, though all three run the same java, and the entry starts it through a
// symlink to that java.
func TestLinuxQuitSignalsOnlyTheJavaProcessInTheAppsLaunchUnit(t *testing.T) {
	procs, out, err := quitEditor(t, "Exec=/opt/editor/bin/editor-runtime -jar /opt/editor/editor.jar",
		platform.Process{PID: 20, Name: "java", ControlGroup: editorUnit},
		platform.Process{PID: 21, Name: "java", ControlGroup: otherUnit},
		platform.Process{PID: 22, Name: "java", ControlGroup: sessionUnit},
	)
	if err != nil {
		t.Fatal(err)
	}
	if want := []fake.SignalCall{{PID: 20, Signal: platform.SignalTerminate}}; !reflect.DeepEqual(procs.Signals(), want) {
		t.Fatalf("signals = %+v, want only the editor's process", procs.Signals())
	}
	if out.Found != 1 || out.Terminated != 1 {
		t.Fatalf("outcome = %+v", out)
	}
}

// An entry's Exec line is never evidence. A process outside the launch unit that the line seems to name, java through a
// symlink, a program found through an env PATH, or java itself, is left alone, and the quit is refused, not guessed.
func TestLinuxQuitRefusesAProcessTheExecLineSeemsToName(t *testing.T) {
	for _, c := range []struct {
		exec    string
		process platform.Process
	}{
		{"Exec=/opt/editor/bin/editor-runtime -jar /opt/editor/editor.jar", platform.Process{PID: 30, Name: "editor-runtime", ControlGroup: sessionUnit}},
		{"Exec=env PATH=/opt/editor/bin editor", platform.Process{PID: 31, Name: "editor", ControlGroup: sessionUnit}},
		{"Exec=java -jar /opt/editor/editor.jar", platform.Process{PID: 32, Name: "java", ControlGroup: otherUnit}},
		{"Exec=editor", platform.Process{PID: 33, Name: "editor"}},
	} {
		procs, _, err := quitEditor(t, c.exec, c.process)
		if !errors.Is(err, ErrUnattributableApp) || len(procs.Signals()) != 0 {
			t.Fatalf("%s: err = %v, signals = %+v; want a refusal and no signal", c.exec, err, procs.Signals())
		}
	}
}

// An app with no process anywhere is not running: nothing is refused or signalled.
func TestLinuxQuitOfAnAppThatIsNotRunningSignalsNothing(t *testing.T) {
	procs, out, err := quitEditor(t, "Exec=editor", platform.Process{PID: 40, Name: "builder", ControlGroup: otherUnit})
	if err != nil || out.Found != 0 || len(procs.Signals()) != 0 {
		t.Fatalf("outcome = %+v, err = %v, signals = %+v", out, err, procs.Signals())
	}
}

// An app Nevermind opened runs in the scope Nevermind's launch made for it, so its Quit signals it; a process the app
// moved below that scope is the app's too.
func TestLinuxQuitSignalsTheAppNevermindLaunched(t *testing.T) {
	scope := "/user.slice/user@1000.service/app.slice/" +
		platform.AppLaunchScope(platform.NevermindLaunchUnitLauncher, platform.DesktopFileID(editorEntry), "1f2e")
	procs, out, err := quitEditor(t, "Exec=editor",
		platform.Process{PID: 50, Name: "editor", ControlGroup: scope},
		platform.Process{PID: 51, Name: "editor-worker", ControlGroup: scope + "/workers"},
	)
	if err != nil || out.Found != 2 || len(procs.Signals()) != 2 {
		t.Fatalf("outcome = %+v, err = %v, signals = %+v", out, err, procs.Signals())
	}
}

// Quit All asks the app whose process runs in its launch unit and leaves running, apart, the app that seems to run by
// name but whose processes it cannot attribute: it never signals that app's process.
func TestQuitAllLeavesAnAppItCannotAttributeRunning(t *testing.T) {
	procs := fake.NewProcesses(
		platform.Process{PID: 60, Name: "editor", ControlGroup: editorUnit},
		platform.Process{PID: 61, Name: "builder", ControlGroup: sessionUnit},
	)
	quitter := &Quitter{Processes: procs, Clock: fake.NewClock(), Self: 999, Grace: time.Second, Poll: 250 * time.Millisecond}
	services := linuxEntryServices(t, quitter, "Exec=editor")
	builder := "/usr/share/applications/org.example.Builder.desktop"
	if err := services.ports.FS.WriteFile(builder, []byte("[Desktop Entry]\nType=Application\nName=Builder\nExec=builder\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	installed := []App{{Name: "Editor", Path: editorEntry}, {Name: "Builder", Path: builder}}
	withRunningState(t, services, procs, installed)
	outcome, err := services.QuitAllApps()
	if err != nil {
		t.Fatal(err)
	}
	if len(outcome.Asked) != 1 || outcome.Asked[0].Name != "Editor" || len(outcome.LeftRunning) != 1 || outcome.LeftRunning[0].Name != "Builder" {
		t.Fatalf("outcome = %+v; want Editor asked and Builder left running", outcome)
	}
	if want := []fake.SignalCall{{PID: 60, Signal: platform.SignalTerminate}}; !reflect.DeepEqual(procs.Signals(), want) {
		t.Fatalf("signals = %+v, want only the editor's process", procs.Signals())
	}
}

// withRunningState gives the services an index of the installed apps and a running state read from the process table,
// as the palette's own refresh leaves them.
func withRunningState(t *testing.T, services *Services, procs platform.Processes, installed []App) {
	t.Helper()
	clock := fake.NewClock()
	services.Index = NewIndex(IndexOptions{Clock: clock, Scan: func() (ScanResult, error) {
		return ScanResult{Apps: installed, Complete: true}, nil
	}})
	if err := services.Index.Scan(); err != nil {
		t.Fatal(err)
	}
	services.Running = NewRunning(RunningOptions{Candidates: services.Index.Apps, Clock: clock, Processes: procs,
		Files: services.ports.FS, Platform: "linux"})
	if _, err := services.Running.Refresh("test"); err != nil {
		t.Fatal(err)
	}
}
