package install

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

type failedTrashCleanup struct{ *fake.FS }

func (f failedTrashCleanup) Rename(old, name string) error {
	if strings.HasPrefix(filepath.Base(name), trashPrefix) {
		return errors.New("injected cleanup failure")
	}
	return f.FS.Rename(old, name)
}

func TestPublicationReportedWhenOldVersionCleanupFails(t *testing.T) {
	files := fake.NewFS()
	clock := fake.NewClock()
	if err := Install(files, clock, root, "acme.good", contents("acme.good", "package main\n// old\n")); err != nil {
		t.Fatal(err)
	}
	published, err := InstallContextResult(context.Background(), failedTrashCleanup{files}, clock, root, "acme.good", contents("acme.good", "package main\n// new\n"))
	if !published || err == nil {
		t.Fatalf("published = %v, error = %v", published, err)
	}
	data, err := files.ReadFile(root + "/acme.good/main.go")
	if err != nil || string(data) != "package main\n// new\n" {
		t.Fatalf("published source = %q, %v", data, err)
	}
}

func TestSweepRecoversInterruptedReplacement(t *testing.T) {
	files := fake.NewFS()
	clock := fake.NewClock()
	if err := Install(files, clock, root, "acme.good", contents("acme.good", "package main\n// old\n")); err != nil {
		t.Fatal(err)
	}
	backup := root + "/" + replacementPrefix + "YWNtZS5nb29k.1"
	if err := files.Rename(root+"/acme.good", backup); err != nil {
		t.Fatal(err)
	}
	if err := Sweep(files, root); err != nil {
		t.Fatal(err)
	}
	data, err := files.ReadFile(root + "/acme.good/main.go")
	if err != nil || string(data) != "package main\n// old\n" {
		t.Fatalf("recovered source %q: %v", data, err)
	}
}

func TestSweepPreservesReplacementWhenTargetExists(t *testing.T) {
	files := fake.NewFS()
	backup := root + "/" + replacementPrefix + "YWNtZS5nb29k.1"
	files.Seed(backup+"/main.go", []byte("old"))
	files.Seed(root+"/acme.good/main.go", []byte("new"))
	if err := Sweep(files, root); err != nil {
		t.Fatal(err)
	}
	if data, err := files.ReadFile(root + "/" + archivePrefix + "YWNtZS5nb29k.1/main.go"); err != nil || string(data) != "old" {
		t.Fatalf("backup %q: %v", data, err)
	}
}

type failedReplacementRenames struct {
	*fake.FS
	calls int
}

func (f *failedReplacementRenames) Rename(old, new string) error {
	f.calls++
	if f.calls == 2 || f.calls == 3 {
		return errors.New("injected rename failure")
	}
	return f.FS.Rename(old, new)
}

func TestFailedPublicationAndRollbackPreservesRecoveryCopy(t *testing.T) {
	files := fake.NewFS()
	clock := fake.NewClock()
	if err := Install(files, clock, root, "acme.good", contents("acme.good", "package main\n// old\n")); err != nil {
		t.Fatal(err)
	}
	failing := &failedReplacementRenames{FS: files}
	published, err := InstallContextResult(context.Background(), failing, clock, root, "acme.good", contents("acme.good", "package main\n// new\n"))
	if published || err == nil {
		t.Fatalf("published %v, error %v", published, err)
	}
	if err := Sweep(files, root); err != nil {
		t.Fatal(err)
	}
	data, err := files.ReadFile(root + "/acme.good/main.go")
	if err != nil || string(data) != "package main\n// old\n" {
		t.Fatalf("recovered %q: %v", data, err)
	}
}

func TestCompletedReplacementCrashThenUninstallDoesNotRestore(t *testing.T) {
	files := fake.NewFS()
	clock := fake.NewClock()
	files.Seed(root+"/"+replacementPrefix+"YWNtZS5nb29k.1/main.go", []byte("old"))
	files.Seed(root+"/acme.good/main.go", []byte("new"))
	activeStage := root + "/" + stagingPrefix + "another-extension"
	files.Seed(activeStage+"/main.go", []byte("checking"))
	if err := Uninstall(files, clock, root, "acme.good"); err != nil {
		t.Fatal(err)
	}
	if _, err := files.Lstat(activeStage); err != nil {
		t.Fatalf("uninstall removed another extension's active staging directory: %v", err)
	}
	if err := Sweep(files, root); err != nil {
		t.Fatal(err)
	}
	if _, err := files.Lstat(root + "/acme.good"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("uninstalled target: %v", err)
	}
	if data, err := files.ReadFile(root + "/" + archivePrefix + "YWNtZS5nb29k.1/main.go"); err != nil || string(data) != "old" {
		t.Fatalf("displaced source %q: %v", data, err)
	}
}

func TestSweepRefusesAmbiguousRecovery(t *testing.T) {
	files := fake.NewFS()
	files.Seed(root+"/"+replacementPrefix+"YWNtZS5nb29k.1/main.go", []byte("one"))
	files.Seed(root+"/"+replacementPrefix+"YWNtZS5nb29k.2/main.go", []byte("two"))
	if err := Sweep(files, root); err == nil {
		t.Fatal("expected ambiguity error")
	}
	if _, err := files.Lstat(root + "/acme.good"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("target: %v", err)
	}
}

func TestPublishCheckedPreservesChangedDisplacedDirectory(t *testing.T) {
	files := fake.NewFS()
	clock := fake.NewClock()
	if err := Install(files, clock, root, "acme.good", contents("acme.good", "package main\n// old\n")); err != nil {
		t.Fatal(err)
	}
	staging, _, err := Stage(files, clock, root, "acme.good", contents("acme.good", "package main\n// new\n"))
	if err != nil {
		t.Fatal(err)
	}
	conflict := errors.New("conflict")
	published, err := PublishChecked(context.Background(), files, clock, root, "acme.good", staging, func(displaced string) error {
		if err := files.WriteFile(root+"/"+displaced+"/main.go", []byte("manual edit"), 0600); err != nil {
			return err
		}
		return conflict
	})
	if published || !errors.Is(err, conflict) {
		t.Fatalf("published %v, error %v", published, err)
	}
	data, err := files.ReadFile(root + "/acme.good/main.go")
	if err != nil || string(data) != "manual edit" {
		t.Fatalf("source %q: %v", data, err)
	}
}
