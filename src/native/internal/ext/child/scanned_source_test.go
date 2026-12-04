package child

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/bundle"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/platform/real"
)

const scannedSource = "package main\n\nimport api \"github.com/pablopunk/nvm/native/internal/ext/api\"\n\nfunc Commands(ctx api.Context) ([]api.Command, error) { return nil, nil }\n"

// scannedFolder writes an extension folder and returns its main.go path and the revision a scan gives it.
func scannedFolder(t *testing.T) (string, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "acme.scanned")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"apiVersion":"1.0","id":"acme.scanned","title":"Scanned"}`
	for name, text := range map[string]string{bundle.ManifestFile: manifest, bundle.SourceFile: scannedSource} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	scanned := bundle.Load(real.NewPorts().FS, dir)
	if !scanned.Runnable() {
		t.Fatalf("the folder does not scan: %v", scanned.Problems)
	}
	return filepath.Join(dir, bundle.SourceFile), scanned.Hash
}

// TestAChildRunsOnlyTheRevisionTheHostScanned: the folder loads while it hashes to the scanned revision; a source
// changed between the scan and the child's start is refused with the message that makes the host scan again, so the
// changed code never runs under the old revision's services and grants.
func TestAChildRunsOnlyTheRevisionTheHostScanned(t *testing.T) {
	path, revision := scannedFolder(t)
	if source, err := loadScannedSource(path, revision); err != nil || source != scannedSource {
		t.Fatalf("scanned load = %q, %v", source, err)
	}
	changed := scannedSource + "\nfunc RootItems(ctx api.Context) ([]api.Item, error) { return nil, nil }\n"
	if err := os.WriteFile(path, []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadScannedSource(path, revision); !errors.Is(err, errSourceChanged) {
		t.Fatalf("load after the change = %v, want errSourceChanged", err)
	}
	var out bytes.Buffer
	serveIn(modeExtension, path, revision, 0, api.Identity{ID: "acme.scanned"}, bytes.NewReader(nil), &out)
	var ready protocol.Ready
	if err := json.Unmarshal(bytes.SplitN(out.Bytes(), []byte("\n"), 2)[0], &ready); err != nil {
		t.Fatal(err)
	}
	if ready.OK || ready.Failure == nil || ready.Failure.Message != protocol.SourceChangedMessage {
		t.Fatalf("ready = %+v; want the source-changed refusal", ready)
	}
}

func TestTheRevisionArgumentIsFoundAmongTheChildsArguments(t *testing.T) {
	args := []string{"{}", protocol.ProgramArg, protocol.RevisionArgPrefix + "abc"}
	if got := protocol.RevisionOf(args); got != "abc" {
		t.Fatalf("revision = %q", got)
	}
	if protocol.RevisionOf([]string{"{}"}) != "" {
		t.Fatal("a revision was found where none was given")
	}
}
