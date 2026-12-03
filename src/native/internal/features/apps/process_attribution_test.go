package apps

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// editorProgram is the program file of the editor app the Linux quit tests install.
const editorProgram = "/opt/editor/bin/editor"

// linuxEntryServices are Linux app services over an installed editor: its program file and a desktop entry whose Exec
// line is exec.
func linuxEntryServices(t *testing.T, quitter *Quitter, exec string) *Services {
	t.Helper()
	files := fake.NewFS()
	for _, dir := range []string{"/usr/share/applications", "/opt/editor/bin"} {
		if err := files.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := files.WriteFile(editorProgram, []byte("program"), 0o755); err != nil {
		t.Fatal(err)
	}
	entry := "[Desktop Entry]\nType=Application\nName=Editor\n" + exec + "\n"
	if err := files.WriteFile(editorEntry, []byte(entry), 0o644); err != nil {
		t.Fatal(err)
	}
	return &Services{ports: platform.Ports{FS: files}, platform: "linux", Quitter: quitter}
}

const editorEntry = "/usr/share/applications/editor.desktop"

// Two processes are named java; only one runs the editor's own program. Quit signals that one and leaves the other,
// such as a build or a server of the same user, alone.
func TestLinuxQuitSignalsOnlyTheJavaProcessThatRunsTheAppsProgram(t *testing.T) {
	procs := fake.NewProcesses(
		platform.Process{PID: 20, Name: "java", Executable: editorProgram},
		platform.Process{PID: 21, Name: "java", Executable: "/usr/lib/jvm/java-21/bin/java"},
	)
	quitter := &Quitter{Processes: procs, Clock: fake.NewClock(), Self: 999, Grace: time.Second, Poll: 250 * time.Millisecond}
	services := linuxEntryServices(t, quitter, "Exec="+editorProgram+" %F")
	out, err := services.QuitApp(App{Name: "Editor", Path: editorEntry})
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

// An entry that starts a shared program, such as java -jar, names no process of its own: Quit refuses and signals
// nothing, rather than every java process of the user.
func TestLinuxQuitRefusesAnAppThatRunsUnderASharedProgram(t *testing.T) {
	for _, exec := range []string{"Exec=java -jar /opt/editor/editor.jar", "Exec=env EDITOR_HOME=/opt/editor python3 -m editor", "Exec=sh -c editor"} {
		procs := fake.NewProcesses(
			platform.Process{PID: 20, Name: "java", Executable: "/usr/lib/jvm/java-21/bin/java"},
			platform.Process{PID: 21, Name: "python3", Executable: "/usr/bin/python3.12"},
			platform.Process{PID: 22, Name: "sh", Executable: "/usr/bin/dash"},
		)
		quitter := &Quitter{Processes: procs, Clock: fake.NewClock(), Self: 999}
		services := linuxEntryServices(t, quitter, exec)
		if _, err := services.QuitApp(App{Name: "Editor", Path: editorEntry}); !errors.Is(err, ErrUnattributableApp) {
			t.Fatalf("%s: err = %v, want ErrUnattributableApp", exec, err)
		}
		if len(procs.Signals()) != 0 {
			t.Fatalf("%s: signals = %+v, want none", exec, procs.Signals())
		}
	}
}

// A process that only took the app's name, or whose program cannot be read, is not the app's.
func TestLinuxQuitDoesNotTrustAProcessName(t *testing.T) {
	procs := fake.NewProcesses(
		platform.Process{PID: 30, Name: "editor", Executable: "/home/user/bin/fake-editor"},
		platform.Process{PID: 31, Name: "editor"},
	)
	quitter := &Quitter{Processes: procs, Clock: fake.NewClock(), Self: 999}
	services := linuxEntryServices(t, quitter, "Exec="+editorProgram)
	out, err := services.QuitApp(App{Name: "Editor", Path: editorEntry})
	if err != nil || out.Found != 0 || len(procs.Signals()) != 0 {
		t.Fatalf("outcome = %+v, err = %v, signals = %+v", out, err, procs.Signals())
	}
}
