package supervisor

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/ext/services"
	"github.com/pablopunk/nvm/native/internal/features/files"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// fixedFileIndex answers the index with one note, so each index method of the fixture has a known answer.
type fixedFileIndex struct{ root string }

func (f fixedFileIndex) Roots() []string { return []string{f.root} }

func (f fixedFileIndex) Search(context.Context, files.Query) []files.Result {
	return []files.Result{{Path: f.root + "/notes/todo.txt", Name: "todo.txt", Kind: files.KindFile}}
}

func (fixedFileIndex) Rebuild() int { return 1 }

func (fixedFileIndex) Status() files.Status { return files.Status{Ready: true, Entries: 1} }

// TestFilesFixtureUsesEveryFilesMethodThroughTheChild runs the files fixture in its child process. Each row shows what the
// host answered for one method of ctx.desktop.files, and the quick look reaches the shell.
func TestFilesFixtureUsesEveryFilesMethodThroughTheChild(t *testing.T) {
	rig := newServicesRig(t)
	rig.deps.FileIndex = fixedFileIndex{root: rig.root}
	rig.deps.Shell = fake.NewShell()
	rig.deps.Capabilities = platform.NewCapabilities(platform.CapabilityShellQuickLook)
	if err := rig.deps.Files.MkdirAll(rig.root+"/notes", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := rig.deps.Files.WriteFile(rig.root+"/notes/todo.txt", []byte("buy milk"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := servicedRuntime(t, "acme.files", rig, fixtureManifest("acme.files", api.CapabilityDesktopFiles, api.CapabilitySystem))

	want := map[string]string{
		"recent":    "recent count=1 first=todo.txt",
		"search":    "search count=1 first=todo.txt",
		"snapshot":  "snapshot images=1",
		"roots":     "roots count=1",
		"reindex":   "reindex count=1",
		"text":      "text buy milk",
		"write":     "write out.txt",
		"quicklook": "quicklook shown=true",
		"pictures":  "pictures count=0",
		"move":      "move refused=true",
	}
	for query, title := range want {
		if got := rowTitle(t, r, query); got != title {
			t.Errorf("%s row = %q, want %q", query, got, title)
		}
	}
}

// TestFilesFixtureAsksBeforeItMovesANoteToTheTrash runs the Trash question fixture through the child: the palette action
// shows the host's question with the note's path, a declined answer leaves the note, and an accepted one reaches the
// system's Trash.
func TestFilesFixtureAsksBeforeItMovesANoteToTheTrash(t *testing.T) {
	rig := newServicesRig(t)
	rig.deps.FileIndex = fixedFileIndex{root: rig.root}
	shell := fake.NewShell()
	rig.deps.Shell = shell
	var questions []services.Question
	rig.deps.Confirm = func(_ context.Context, question services.Question) (bool, error) {
		questions = append(questions, question)
		return len(questions) > 1, nil
	}
	note := rig.root + "/notes/trash-me.txt"
	if err := os.MkdirAll(rig.root+"/notes", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(note, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := servicedRuntime(t, "acme.files", rig, fixtureManifest("acme.files", api.CapabilityDesktopFiles, api.CapabilitySystem))

	if toast := runTrashNote(t, r); toast.Tone != "error" || len(shell.Calls()) != 0 {
		t.Fatalf("declined: toast %+v, shell calls %+v", toast, shell.Calls())
	}
	if toast := runTrashNote(t, r); toast.Message != "trash moved=true" {
		t.Fatalf("accepted: toast %+v", toast)
	}
	if calls := shell.Calls(); len(calls) != 1 || calls[0].Op != fake.OpShellTrash || calls[0].Arg != note {
		t.Fatalf("shell calls = %+v", calls)
	}
	if len(questions) != 2 || questions[0].Action != "move "+note+" to the Trash" {
		t.Fatalf("questions = %+v", questions)
	}
}

func runTrashNote(t *testing.T, r *Runtime) api.Toast {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	response, err := r.Call(ctx, protocol.MethodRun, "", &api.Invocation{Ref: api.ActionRef{ID: "trash-note"}})
	if err != nil || response.Failure != nil {
		t.Fatalf("run: %v %+v", err, response.Failure)
	}
	var result api.Result
	if err := json.Unmarshal(response.Data, &result); err != nil || result.Toast == nil {
		t.Fatalf("result: %s %v", response.Data, err)
	}
	return *result.Toast
}
