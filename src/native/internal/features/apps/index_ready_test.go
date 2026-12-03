package apps

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/store"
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

// Two installs of one name stay two apps in the index, even when their paths differ only in case, as on a
// case-sensitive volume; the exact same target listed twice is one. The order is the platform's: name, then path.
func TestDistinctTargetsKeepEveryInstallOfAName(t *testing.T) {
	got := DistinctTargetsSorted([]App{
		{Name: "Notes", Path: "/Users/u/Applications/Notes.app"},
		{Name: "Notes", Path: "/Applications/Notes.app"},
		{Name: "notes", Path: "/Applications/notes.app"},
		{Name: "Notes", Path: "/Applications/Notes.app"},
		{Name: "Mail", Path: "/Applications/Mail.app"},
	})
	var paths []string
	for _, app := range got {
		paths = append(paths, app.Path)
	}
	want := []string{"/Applications/Mail.app", "/Applications/Notes.app", "/Applications/notes.app", "/Users/u/Applications/Notes.app"}
	if !reflect.DeepEqual(paths, want) {
		t.Fatalf("paths = %v; want %v", paths, want)
	}
}

// The palette row of a name is the one main chose over the platform's listing: the last by name, then path. A system
// "notes" and a user "Notes" keep the user's copy, whatever the case of their names.
func TestThePaletteRowOfANameIsTheOneThePlatformOrderKeeps(t *testing.T) {
	system := App{Name: "notes", Path: "/Applications/Notes.app"}
	user := App{Name: "Notes", Path: "/Users/u/Applications/Notes.app"}
	for _, listed := range [][]App{{system, user}, {user, system}} {
		rows := DedupeAndSort(DistinctTargetsSorted(listed))
		if len(rows) != 1 || rows[0].Path != user.Path {
			t.Fatalf("rows over %v = %v; want the user's copy", listed, rows)
		}
	}
}

// A list saved by a build that kept one app per name is shown, but it is not a usable listing until a scan lands: it
// may hide a second install of a name.
func TestAOneRowPerNameCacheIsNotReady(t *testing.T) {
	cache := &MemoryCache{}
	_ = cache.Save(Snapshot{Version: 1, Apps: []App{{Name: "Notes", Path: "/Applications/Notes.app"}}})
	index := NewIndex(IndexOptions{Scan: (&scriptedScanner{results: []scriptedResult{{err: errors.New("unused")}}}).scan, Cache: cache, Clock: fake.NewClock()})
	mustLoad(t, index)
	if len(index.Apps()) != 1 {
		t.Fatalf("apps = %v; want the saved list shown", index.Apps())
	}
	if err := index.Ready(); !errors.Is(err, ErrCatalogLoading) {
		t.Fatalf("Ready over a one-row-per-name cache = %v; want ErrCatalogLoading", err)
	}
}

// A fresh profile has no cache file: the production store's default is no saved list, not an empty one.
func TestAMissingCacheFileIsNotReady(t *testing.T) {
	st, err := store.Open(fake.NewFS(), fake.NewClock(), "/data")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	index := NewIndex(IndexOptions{Scan: (&scriptedScanner{results: []scriptedResult{{err: errors.New("unused")}}}).scan,
		Cache: NewCollectionCache(NewCacheDocument(st)), Clock: fake.NewClock()})
	mustLoad(t, index)
	if err := index.Ready(); !errors.Is(err, ErrCatalogLoading) {
		t.Fatalf("Ready over a missing cache file = %v; want ErrCatalogLoading", err)
	}
}
