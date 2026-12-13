package noticeactions

import (
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/store"
)

func newBook(t *testing.T, clock *fake.Clock, files *fake.FS) (*Book, *store.Store) {
	t.Helper()
	st, err := store.Open(files, clock, "/cfg", store.WithDebounce(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	return New(DocumentIn(st), clock.Now), st
}

func TestARememberedActionResolvesToTheExtensionThatPostedIt(t *testing.T) {
	clock, files := fake.NewClock(), fake.NewFS()
	book, _ := newBook(t, clock, files)
	id, err := book.Remember("nevermind.scheduled-prompts", api.NotificationAction{Command: "open-result", Arguments: map[string]string{"id": "p1"}})
	if err != nil {
		t.Fatal(err)
	}
	entry, ok := book.Resolve(id)
	if !ok || entry.ExtensionID != "nevermind.scheduled-prompts" || entry.Command != "open-result" || entry.Arguments["id"] != "p1" {
		t.Fatalf("entry = %+v, %v", entry, ok)
	}
	if _, ok := book.Resolve("nvm-unknown"); ok {
		t.Fatal("an identifier the book never issued must not resolve")
	}
}

func TestAnActionSurvivesARestartAndExpires(t *testing.T) {
	clock, files := fake.NewClock(), fake.NewFS()
	book, st := newBook(t, clock, files)
	id, err := book.Remember("ext", api.NotificationAction{Command: "c"})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, _ := newBook(t, clock, files)
	if _, ok := reopened.Resolve(id); !ok {
		t.Fatal("the action was lost across a restart")
	}
	clock.Advance(KeepFor + time.Hour)
	if _, ok := reopened.Resolve(id); ok {
		t.Fatal("an action past its keep time must not resolve")
	}
}

func TestTheBookKeepsOnlyTheNewestActionsAndRefusesInvalidOnes(t *testing.T) {
	clock, files := fake.NewClock(), fake.NewFS()
	book, _ := newBook(t, clock, files)
	if _, err := book.Remember("ext", api.NotificationAction{}); err == nil {
		t.Fatal("an action without a command must be refused")
	}
	first, _ := book.Remember("ext", api.NotificationAction{Command: "c"})
	for range MaxKept {
		clock.Advance(time.Second)
		if _, err := book.Remember("ext", api.NotificationAction{Command: "c"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, ok := book.Resolve(first); ok {
		t.Fatal("the oldest action must be dropped past MaxKept")
	}
}
