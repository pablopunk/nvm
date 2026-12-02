package clipboard

import (
	"errors"
	"testing"
	"time"
)

var versionTestTime = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

func TestTextCopiedAgainWithOtherSpacesKeepsItsIDButGetsANewVersion(t *testing.T) {
	first, again := textEntry("secret", versionTestTime), textEntry(" secret\n", versionTestTime)
	if first.ID != again.ID {
		t.Fatalf("ids %q and %q, want one id for the trimmed text", first.ID, again.ID)
	}
	if first.Version() == again.Version() {
		t.Fatal("two contents share a version")
	}
	if first.Version() != textEntry("secret", versionTestTime.Add(1)).Version() {
		t.Fatal("the copy time changed the version of the same content")
	}
}

func TestVersionsOfFileListsDoNotCollideAcrossPathBoundaries(t *testing.T) {
	split := Entry{ID: "files:x", Kind: KindFiles, Paths: []string{"/a", "/b"}}
	joined := Entry{ID: "files:x", Kind: KindFiles, Paths: []string{"/a1:/b"}}
	if split.Version() == joined.Version() {
		t.Fatal("two file lists share a version")
	}
}

func TestGetVersionReturnsOnlyTheContentThatWasRead(t *testing.T) {
	h := newHarness(t)
	read := textEntry("secret", h.clock.Now())
	mustRemember(t, h.history, read)
	if got, ok := h.history.GetVersion(VersionOf(read)); !ok || got.Text != "secret" {
		t.Fatalf("GetVersion = %+v, %v", got, ok)
	}
	mustRemember(t, h.history, textEntry(" secret\n", h.clock.Now()))
	if got, ok := h.history.GetVersion(VersionOf(read)); ok {
		t.Fatalf("GetVersion after the item was replaced = %+v", got)
	}
}

func TestRemoveVersionsRemovesAllOrNone(t *testing.T) {
	h := newHarness(t)
	kept, replaced := textEntry("kept", h.clock.Now()), textEntry("replaced", h.clock.Now())
	mustRemember(t, h.history, kept)
	mustRemember(t, h.history, replaced)
	versions := []ItemVersion{VersionOf(kept), VersionOf(replaced)}
	mustRemember(t, h.history, textEntry("replaced ", h.clock.Now()))
	if removed, err := h.history.RemoveVersions(versions); !errors.Is(err, ErrVersionChanged) || removed != 0 {
		t.Fatalf("RemoveVersions after a replacement = %d, %v", removed, err)
	}
	if h.history.Len() != 2 {
		t.Fatalf("a refused removal left %d items, want 2", h.history.Len())
	}
	current, _ := h.history.Get(replaced.ID)
	if removed, err := h.history.RemoveVersions([]ItemVersion{VersionOf(kept), VersionOf(current)}); err != nil || removed != 2 {
		t.Fatalf("RemoveVersions = %d, %v", removed, err)
	}
}

func mustRemember(t *testing.T, history *History, entry Entry) {
	t.Helper()
	if err := history.Remember(entry); err != nil {
		t.Fatal(err)
	}
}
