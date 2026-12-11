package install

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

type failedTrashCleanup struct{ *fake.FS }

func (f failedTrashCleanup) Remove(name string) error {
	if strings.Contains(name, replacementPrefix) {
		return errors.New("injected cleanup failure")
	}
	return f.FS.Remove(name)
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
	if data, err := files.ReadFile(backup + "/main.go"); err != nil || string(data) != "old" {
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
