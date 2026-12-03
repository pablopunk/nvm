package apps

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// Before a saved list or a scan lands, the empty index is "not known yet", not "no apps"; a failed first scan says why.
func TestAnIndexIsReadyOnlyOnceAListLanded(t *testing.T) {
	scanner := &scriptedScanner{results: []scriptedResult{{err: errors.New("disk asleep")}, {apps: []App{{Name: "Notes", Path: "/Applications/Notes.app"}}, complete: true}}}
	index := NewIndex(IndexOptions{Scan: scanner.scan, Cache: &MemoryCache{}, Clock: fake.NewClock()})
	if err := index.Ready(); !errors.Is(err, ErrCatalogLoading) {
		t.Fatalf("cold index Ready = %v; want ErrCatalogLoading", err)
	}
	mustLoad(t, index)
	if err := index.Ready(); !errors.Is(err, ErrCatalogLoading) {
		t.Fatalf("an empty cache made the index ready: %v", err)
	}
	if err := index.Scan(); err == nil {
		t.Fatal("the failing scan succeeded")
	}
	if err := index.Ready(); err == nil || !strings.Contains(err.Error(), "disk asleep") {
		t.Fatalf("after a failed scan Ready = %v; want the scan's failure", err)
	}
	if err := index.Scan(); err != nil {
		t.Fatal(err)
	}
	if err := index.Ready(); err != nil {
		t.Fatalf("after a scan Ready = %v", err)
	}
}

// A list an earlier run saved is usable at once, before this run's scan.
func TestASavedListMakesTheIndexReady(t *testing.T) {
	cache := &MemoryCache{}
	_ = cache.Save(Snapshot{Version: SnapshotVersion, Apps: []App{{Name: "Notes", Path: "/Applications/Notes.app"}}})
	index := NewIndex(IndexOptions{Scan: (&scriptedScanner{results: []scriptedResult{{err: errors.New("unused")}}}).scan, Cache: cache, Clock: fake.NewClock()})
	mustLoad(t, index)
	if err := index.Ready(); err != nil {
		t.Fatalf("Ready = %v", err)
	}
}

// Two installs of one name stay two apps in the index, each with its own target; the same target listed twice is one.
func TestDistinctTargetsKeepEveryInstallOfAName(t *testing.T) {
	got := DistinctTargetsSorted([]App{
		{Name: "Notes", Path: "/Users/u/Applications/Notes.app"},
		{Name: "Notes", Path: "/Applications/Notes.app"},
		{Name: "notes", Path: "/APPLICATIONS/notes.app"},
		{Name: "Mail", Path: "/Applications/Mail.app"},
	}, lowerIdentity)
	var paths []string
	for _, app := range got {
		paths = append(paths, app.Path)
	}
	want := []string{"/Applications/Mail.app", "/Users/u/Applications/Notes.app", "/APPLICATIONS/notes.app"}
	if !reflect.DeepEqual(paths, want) {
		t.Fatalf("paths = %v; want %v", paths, want)
	}
}
