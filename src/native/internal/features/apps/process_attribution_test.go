package apps

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// The editor app the Linux quit tests install: its desktop entry, and the unit a GNOME launch puts it in.
const (
	editorEntry = "/usr/share/applications/org.example.editor-app.desktop"
	editorUnit  = `app-gnome-org.example.editor\x2dapp-4242.scope`
	// otherUnit is the launch unit of another app, and sessionUnit the login session a terminal's processes run in.
	otherUnit   = "app-gnome-org.example.Builder-77.scope"
	sessionUnit = "session-2.scope"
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
		platform.Process{PID: 20, Name: "java", Unit: editorUnit},
		platform.Process{PID: 21, Name: "java", Unit: otherUnit},
		platform.Process{PID: 22, Name: "java", Unit: sessionUnit},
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
		{"Exec=/opt/editor/bin/editor-runtime -jar /opt/editor/editor.jar", platform.Process{PID: 30, Name: "editor-runtime", Unit: sessionUnit}},
		{"Exec=env PATH=/opt/editor/bin editor", platform.Process{PID: 31, Name: "editor", Unit: sessionUnit}},
		{"Exec=java -jar /opt/editor/editor.jar", platform.Process{PID: 32, Name: "java", Unit: otherUnit}},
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
	procs, out, err := quitEditor(t, "Exec=editor", platform.Process{PID: 40, Name: "builder", Unit: otherUnit})
	if err != nil || out.Found != 0 || len(procs.Signals()) != 0 {
		t.Fatalf("outcome = %+v, err = %v, signals = %+v", out, err, procs.Signals())
	}
}

// The unit must be the one a launch makes for exactly this desktop ID: the ID as a launcher, another ID that starts
// the same, an unescaped dash, or a unit of another shape attributes nothing.
func TestALaunchUnitNamesExactlyOneDesktopID(t *testing.T) {
	id := escapeUnitName("org.example.editor-app")
	for unit, want := range map[string]bool{
		`app-gnome-org.example.editor\x2dapp-4242.scope`:   true,
		`app-org.example.editor\x2dapp-4242.scope`:         true,
		`app-flatpak-org.example.editor\x2dapp@3.service`:  true,
		`app-org.example.editor\x2dapp.service`:            true,
		`app-org.example.editor\x2dapp-other-4242.scope`:   false,
		`app-org.example.editor\x2dapp\x2dbeta-4242.scope`: false,
		"app-gnome-org.example.editor-app-4242.scope":      false,
		`app-gnome-org.example.editor\x2dapp.scope`:        false,
		`session-org.example.editor\x2dapp-4242.scope`:     false,
		`app-gnome-org.example.editor\x2dapp-4242.slice`:   false,
		"": false,
	} {
		if got := unitLaunchedDesktopID(unit, id); got != want {
			t.Errorf("unit %q for %q = %v, want %v", unit, id, got, want)
		}
	}
}

// A desktop file ID is the entry's path below its applications folder, with slashes as dashes.
func TestTheDesktopFileIDOfAnEntry(t *testing.T) {
	for entry, want := range map[string]string{
		"/usr/share/applications/org.gnome.TextEditor.desktop":       "org.gnome.TextEditor",
		"/home/u/.local/share/applications/kde/org.kde.kate.desktop": "kde-org.kde.kate",
		"/opt/editor/editor.desktop":                                 "",
		"/usr/share/applications/editor":                             "",
	} {
		if got := desktopFileID(entry); got != want {
			t.Errorf("ID of %s = %q, want %q", entry, got, want)
		}
	}
	if got, want := escapeUnitName(".hidden-app"), `\x2ehidden\x2dapp`; got != want {
		t.Errorf("escaped = %q, want %q", got, want)
	}
}
