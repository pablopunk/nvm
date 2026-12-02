package codemode

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/features/clipboard"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// clipboardFixture is a runner over a real clipboard history in memory and a fake system clipboard.
type clipboardFixture struct {
	*fixture
	history   *clipboard.History
	clipboard *fake.Clipboard
}

func newClipboardFixture(t *testing.T) *clipboardFixture {
	t.Helper()
	history, err := clipboard.Open(clipboard.NewMemoryPersistence(), fake.NewClock(),
		clipboard.Retention{MaxEntries: 100, MaxAge: 24 * time.Hour, MaxImageBytes: 1 << 30, MaxMemoryBytes: 1 << 30})
	if err != nil {
		t.Fatal(err)
	}
	system := fake.NewClipboard()
	f := newFixture(t, func(opts *Options) {
		opts.History = func() *clipboard.History { return history }
		opts.Clipboard = system
	})
	return &clipboardFixture{fixture: f, history: history, clipboard: system}
}

// remember adds a text copy to the history, newest last.
func (f *clipboardFixture) remember(text string) string {
	f.t.Helper()
	return f.rememberEntry(clipboard.Entry{ID: clipboard.TextID(text), Kind: clipboard.KindText, Text: text})
}

// rememberEntry adds a copy of any kind to the history, newest last.
func (f *clipboardFixture) rememberEntry(entry clipboard.Entry) string {
	f.t.Helper()
	now := time.Now()
	entry.CreatedAt, entry.UsedAt = now, now
	if err := f.history.Remember(entry); err != nil {
		f.t.Fatal(err)
	}
	return entry.ID
}

func (f *clipboardFixture) clipboardText() string {
	text, _ := f.clipboard.ReadText()
	return text
}

// oneTurn is a context whose runs share one turn's handles and private data record, as programs of one turn do.
func oneTurn() context.Context {
	return agent.WithPrivateData(agent.WithHandles(context.Background(), &agent.Handles{}), &agent.PrivateData{})
}

const findAndCopyInvoice = `items, err := ctx.Clipboard().List(api.ClipboardQuery{Text: "invoice"})
if err != nil || len(items) == 0 { return "nothing found", err }
_, err = ctx.Clipboard().Copy(items[0].ID)
return items[0].ID, err`

// Search then copy runs in one turn: the search asks once and makes the turn private, the copy is host code, so it is
// not refused, and asks once with the item's text and the disclosure label. The program never reads the item's id.
func TestSearchThenCopyRunsInOneTurnWithOneQuestionEach(t *testing.T) {
	f := newClipboardFixture(t)
	id := f.remember("invoice 4471 for ACME")
	f.remember("grocery list")
	f.steps.decide = allow
	result := f.run(findAndCopyInvoice)
	if result.Failed || f.clipboardText() != "invoice 4471 for ACME" {
		t.Fatalf("result %+v; the clipboard holds %q", result, f.clipboardText())
	}
	if !result.Private {
		t.Fatal("the run read the clipboard history, but its result is not private")
	}
	if strings.Contains(result.Text, id) {
		t.Fatalf("the model read the item's history id: %s", result.Text)
	}
	contains(t, result.Text, `"clipboard-`, "copied clipboard item clipboard-")
	asked := map[string]int{}
	for _, row := range f.steps.snapshot() {
		if row.asked {
			asked[row.label]++
		}
	}
	if asked["Reading clipboard history"] != 1 || asked["Copying a clipboard item"] != 1 || len(asked) != 2 {
		t.Fatalf("questions %v; want one for the search and one for the copy", asked)
	}
	copyRow := lastRow(t, f.fixture, "Copying a clipboard item")
	contains(t, copyRow.detail, agent.PrivateTurnDisclosure, "Copy back to the clipboard: text, copied", "“invoice 4471 for ACME”")
}

// The copy question shows the item whole with its hidden characters written out, so the user reads what is copied.
func TestTheCopyQuestionPreviewsTheItemWithHiddenCharactersWrittenOut(t *testing.T) {
	f := newClipboardFixture(t)
	f.remember("invoice safe\u202Etxt.exe\nsecond line")
	f.steps.decide = func(row *fakeRow, _ context.Context) (bool, error) {
		return row.label == "Reading clipboard history", nil
	}
	result := f.run(findAndCopyInvoice)
	if !result.Failed || f.clipboardText() != "" {
		t.Fatalf("a declined copy wrote %q: %+v", f.clipboardText(), result)
	}
	contains(t, lastRow(t, f.fixture, "Copying a clipboard item").detail, `“invoice safe\u{202E}txt.exe`+"\nsecond line”")
}

// A delete asks one question that lists every item, and after the allow deletes exactly those, with no second
// confirmation from the services.
func TestDeleteAsksOnceAndDeletesExactlyTheNamedItems(t *testing.T) {
	f := newClipboardFixture(t)
	f.remember("draft password hunter2")
	f.remember("draft email to Sam")
	keep := f.remember("keep this one")
	prompts := 0
	f.steps.decide = func(*fakeRow, context.Context) (bool, error) { prompts++; return true, nil }
	result := f.run(`items, err := ctx.Clipboard().List(api.ClipboardQuery{Text: "draft"})
if err != nil { return nil, err }
var handles []string
for _, item := range items { handles = append(handles, item.ID) }
return ctx.Clipboard().Remove(handles)`)
	if result.Failed || f.history.Len() != 1 {
		t.Fatalf("result %+v, %d items left", result, f.history.Len())
	}
	if _, kept := f.history.Get(keep); !kept {
		t.Fatal("the delete removed an item the program did not name")
	}
	if prompts != 2 {
		t.Fatalf("the user was asked %d times; want the search and the delete once each", prompts)
	}
	contains(t, lastRow(t, f.fixture, "Deleting clipboard items").detail, "Delete 2 clipboard history items. This cannot be undone.",
		"“draft password hunter2”", "“draft email to Sam”")
	contains(t, result.Text, "deleted 2 clipboard items (the user allowed it)")
}

// A handle the turn did not issue is refused before anyone is asked: a raw history id, a made-up handle, and a handle
// another turn or chat issued.
func TestForgedAndForeignHandlesAreRefusedUnasked(t *testing.T) {
	f := newClipboardFixture(t)
	id := f.remember("invoice 4471")
	f.steps.decide = allow
	foreign := f.foundHandle(oneTurn(), "invoice")
	for name, handle := range map[string]string{"raw id": id, "made up": "clipboard-000000000000000000000000", "another turn's": foreign} {
		t.Run(name, func(t *testing.T) {
			before := len(f.steps.snapshot())
			result := f.runIn(oneTurn(), copyHandle(handle))
			if !result.Failed || f.clipboardText() != "" {
				t.Fatalf("a %s handle copied %q: %+v", name, f.clipboardText(), result)
			}
			contains(t, result.Text, "is not a clipboard item found in this turn")
			for _, row := range f.steps.snapshot()[before:] {
				if row.asked {
					t.Fatalf("the user was asked about a %s handle: %+v", name, row)
				}
			}
		})
	}
}

// The programs of one turn share its handles: a later program copies what an earlier one found.
func TestHandlesWorkAcrossTheProgramsOfOneTurn(t *testing.T) {
	f := newClipboardFixture(t)
	f.remember("invoice 4471")
	f.steps.decide = allow
	turn := oneTurn()
	handle := f.foundHandle(turn, "invoice")
	if result := f.runIn(turn, copyHandle(handle)); result.Failed || f.clipboardText() != "invoice 4471" {
		t.Fatalf("result %+v; the clipboard holds %q", result, f.clipboardText())
	}
}

// A stale handle, whose item left the history after the search, is refused before the question.
func TestAHandleWhoseItemLeftTheHistoryIsRefused(t *testing.T) {
	f := newClipboardFixture(t)
	id := f.remember("invoice 4471")
	f.steps.decide = allow
	turn := oneTurn()
	handle := f.foundHandle(turn, "invoice")
	if _, err := f.history.Delete(id); err != nil {
		t.Fatal(err)
	}
	result := f.runIn(turn, copyHandle(handle))
	if !result.Failed || f.clipboardText() != "" {
		t.Fatalf("a stale handle copied %q: %+v", f.clipboardText(), result)
	}
	contains(t, result.Text, "changed or left the history since this turn found it")
	if lastRow(t, f.fixture, "Copying a clipboard item").asked {
		t.Fatal("the user was asked about an item that left the history")
	}
}

// foundHandle runs a search in turn and returns the handle of its first item.
func (f *clipboardFixture) foundHandle(turn context.Context, query string) string {
	f.t.Helper()
	found := f.runIn(turn, `items, err := ctx.Clipboard().List(api.ClipboardQuery{Text: "`+query+`"})
if err != nil || len(items) == 0 { return nil, err }
return items[0].ID, nil`)
	handle := strings.Trim(strings.TrimPrefix(strings.SplitN(found.Text, "\n", 2)[0], "Result: "), `"`)
	if !strings.HasPrefix(handle, "clipboard-") {
		f.t.Fatalf("the search returned %q", found.Text)
	}
	return handle
}

func copyHandle(handle string) string {
	return `_, err := ctx.Clipboard().Copy("` + handle + `")
return nil, err`
}
