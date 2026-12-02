package fake

import (
	"errors"
	"io/fs"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
)

func TestFakeIdentityFollowsMountsAndReplacements(t *testing.T) {
	f := NewFS()
	f.Seed("/home/u/a.txt", []byte("a"))
	f.Seed("/home/u/usb/b.txt", []byte("b"))
	f.Mount("/home/u/usb", "usb")
	home, _ := platform.ReadFileIdentity(f, "/home/u")
	inside, _ := platform.ReadFileIdentity(f, "/home/u/usb/b.txt")
	if home.Device == inside.Device || inside.Device != "usb" {
		t.Fatalf("devices %q and %q", home.Device, inside.Device)
	}
	before, _ := platform.ReadFileIdentity(f, "/home/u/a.txt")
	f.Seed("/home/u/a.txt", []byte("a"))
	if after, _ := platform.ReadFileIdentity(f, "/home/u/a.txt"); after == before {
		t.Fatal("a replaced file kept its identity")
	}
}

func TestFakeRenameNoReplaceKeepsATakenName(t *testing.T) {
	f := NewFS()
	f.Seed("/a", []byte("a"))
	f.Seed("/b", []byte("b"))
	if err := f.RenameNoReplace("/a", "/b"); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("err = %v", err)
	}
	if data, _ := f.ReadFile("/b"); string(data) != "b" {
		t.Fatalf("b = %q", data)
	}
}

func TestReadFileIdentityRefusesAFileSystemWithoutIdentities(t *testing.T) {
	if _, err := platform.ReadFileIdentity(struct{ platform.FS }{NewFS()}, "/"); !errors.Is(err, platform.ErrNoFileIdentity) {
		t.Fatalf("err = %v", err)
	}
}
