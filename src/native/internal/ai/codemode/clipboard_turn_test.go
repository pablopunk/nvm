package codemode

import (
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/features/clipboard"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// In a real turn, search then copy asks two questions, and from the search on everything is private: the copy's
// question, which shows the item, its row and the run's result are live-only, so the saved chat keeps stubs.
func TestATurnThatSearchesAndCopiesIsPrivateFromTheSearchOn(t *testing.T) {
	history, err := clipboard.Open(clipboard.NewMemoryPersistence(), fake.NewClock(),
		clipboard.Retention{MaxEntries: 10, MaxAge: time.Hour, MaxImageBytes: 1 << 20, MaxMemoryBytes: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := history.Remember(clipboard.Entry{ID: clipboard.TextID("invoice 4471"), Kind: clipboard.KindText, Text: "invoice 4471", CreatedAt: now, UsedAt: now}); err != nil {
		t.Fatal(err)
	}
	system := fake.NewClipboard()
	f := newTurnFixture(t, findAndCopyInvoice, func(opts *Options) {
		opts.History = func() *clipboard.History { return history }
		opts.Clipboard = system
	})
	turn := f.start()
	var approvals []agent.Event
	events := drive(turn, func(event agent.Event) {
		approvals = append(approvals, event)
		turn.Decide(event.Call.ID, true)
	})
	if text, _ := system.ReadText(); text != "invoice 4471" {
		t.Fatalf("the clipboard holds %q", text)
	}
	if len(approvals) != 2 || approvals[0].Call.Label != "Reading clipboard history" || approvals[1].Call.Label != "Copying a clipboard item" {
		t.Fatalf("approvals %+v; want the search and the copy", approvals)
	}
	if approvals[0].Private || !approvals[1].Private {
		t.Fatalf("private: search question %v, copy question %v; want only the copy's", approvals[0].Private, approvals[1].Private)
	}
	if copied := endOf(t, events, "Copying a clipboard item"); !copied.Private {
		t.Fatal("the copy's row is saved whole")
	}
	for _, event := range ofKind(events, agent.EventToolEnd) {
		if event.Call.Name == ToolName && !event.Private {
			t.Fatal("the run's result is saved whole")
		}
	}
}
