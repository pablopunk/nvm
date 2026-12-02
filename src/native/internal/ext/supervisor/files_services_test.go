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

// TestFilesFixtureCannotMoveOrTrashFromAnAction runs the fixture's action as the palette and a scheduled job dispatch
// it: Move and Trash are the built-in AI's alone, so the host refuses both, asks nothing, and the note stays.
func TestFilesFixtureCannotMoveOrTrashFromAnAction(t *testing.T) {
	rig := newServicesRig(t)
	rig.deps.FileIndex = fixedFileIndex{root: rig.root}
	shell := fake.NewShell()
	rig.deps.Shell = shell
	asked := false
	rig.deps.Confirm = func(context.Context, services.Question) (bool, error) { asked = true; return true, nil }
	note := rig.root + "/notes/todo.txt"
	if err := os.MkdirAll(rig.root+"/notes", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(note, []byte("buy milk"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := servicedRuntime(t, "acme.files", rig, fixtureManifest("acme.files", api.CapabilityDesktopFiles, api.CapabilitySystem))

	for _, background := range []bool{false, true} {
		if toast := runFixtureAction(t, r, background); toast.Message != "move refused=true trash refused=true" {
			t.Fatalf("background=%v: toast %+v", background, toast)
		}
	}
	if _, err := os.Stat(note); err != nil || asked || len(shell.Calls()) != 0 {
		t.Fatalf("note err %v, asked %v, shell calls %+v", err, asked, shell.Calls())
	}
}

// runFixtureAction dispatches the fixture's action as the manager does: from the palette, or as a scheduled job's
// background run.
func runFixtureAction(t *testing.T, r *Runtime, background bool) api.Toast {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	response, err := r.Call(ctx, protocol.MethodRun, "", &api.Invocation{Ref: api.ActionRef{ID: "change-note"}, Background: background})
	if err != nil || response.Failure != nil {
		t.Fatalf("run: %v %+v", err, response.Failure)
	}
	var result api.Result
	if err := json.Unmarshal(response.Data, &result); err != nil || result.Toast == nil {
		t.Fatalf("result: %s %v", response.Data, err)
	}
	return *result.Toast
}
