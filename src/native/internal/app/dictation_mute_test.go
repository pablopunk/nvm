package app

import (
	"reflect"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

func TestMuteJournalReadsLegacyStateAndPersistsMultipleTargets(t *testing.T) {
	files := fake.NewFS()
	if err := files.MkdirAll("/data", 0o700); err != nil {
		t.Fatal(err)
	}
	journal := fileMuteJournal{files: files, path: "/data/mute.json"}
	if err := files.WriteFile(journal.path, []byte(`{"wasMuted":false}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := journal.Load()
	if err != nil || !reflect.DeepEqual(got, map[string]bool{"": false}) {
		t.Fatalf("legacy journal = %v, %v", got, err)
	}
	want := map[string]bool{"speakers": false, "headphones": true}
	if err := journal.Save(want); err != nil {
		t.Fatal(err)
	}
	got, err = journal.Load()
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("journal = %v, %v, want %v", got, err, want)
	}
}
