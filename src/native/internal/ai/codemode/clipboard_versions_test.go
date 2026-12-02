package codemode

import (
	"context"
	"testing"
)

// replaceWhenAsked answers every question yes and, at the question of label, first copies text into the history, so the
// item the question shows is replaced while the user reads it.
func (f *clipboardFixture) replaceWhenAsked(label, text string) {
	f.steps.decide = func(row *fakeRow, _ context.Context) (bool, error) {
		if row.label == label {
			f.remember(text)
		}
		return true, nil
	}
}

func deleteHandles(handles ...string) string {
	quoted := ""
	for _, handle := range handles {
		quoted += `"` + handle + `", `
	}
	return `return ctx.Clipboard().Remove([]string{` + quoted + `})`
}

// The same text copied again with other spaces keeps the item's id with new content. A copy named by the handle of the
// content the turn read is refused before anyone is asked.
func TestACopyOfAnItemReplacedAfterTheSearchIsRefusedUnasked(t *testing.T) {
	f := newClipboardFixture(t)
	f.remember("invoice 4471")
	f.steps.decide = allow
	turn := oneTurn()
	handle := f.foundHandle(turn, "invoice")
	f.remember("invoice 4471\n\n")
	result := f.runIn(turn, copyHandle(handle))
	if !result.Failed || f.clipboardText() != "" {
		t.Fatalf("a replaced item was copied as %q: %+v", f.clipboardText(), result)
	}
	contains(t, result.Text, "changed or left the history since this turn found it")
	if lastRow(t, f.fixture, "Copying a clipboard item").asked {
		t.Fatal("the user was asked about an item replaced after the search")
	}
}

// An item replaced while the user reads the copy question is not copied: the allow is for the content the question
// showed.
func TestACopyOfAnItemReplacedDuringTheQuestionIsRefused(t *testing.T) {
	f := newClipboardFixture(t)
	f.remember("invoice 4471")
	f.replaceWhenAsked("Copying a clipboard item", "  invoice 4471")
	result := f.run(findAndCopyInvoice)
	if !result.Failed || f.clipboardText() != "" {
		t.Fatalf("an item replaced during the question was copied as %q: %+v", f.clipboardText(), result)
	}
	contains(t, result.Text, "changed or left the history while the user was asked, so nothing was copied")
}

func TestADeleteOfAnItemReplacedAfterTheSearchIsRefusedUnasked(t *testing.T) {
	f := newClipboardFixture(t)
	f.remember("draft one")
	f.steps.decide = allow
	turn := oneTurn()
	handle := f.foundHandle(turn, "draft one")
	f.remember("draft one ")
	result := f.runIn(turn, deleteHandles(handle))
	if !result.Failed || f.history.Len() != 1 {
		t.Fatalf("result %+v, %d items left", result, f.history.Len())
	}
	if lastRow(t, f.fixture, "Deleting clipboard items").asked {
		t.Fatal("the user was asked about an item replaced after the search")
	}
}

// A delete removes all of the items the question listed or none: one item replaced during the question keeps them all.
func TestADeleteWithAnItemReplacedDuringTheQuestionDeletesNothing(t *testing.T) {
	f := newClipboardFixture(t)
	f.remember("draft one")
	f.remember("draft two")
	f.replaceWhenAsked("Deleting clipboard items", "draft two\n")
	result := f.run(`items, err := ctx.Clipboard().List(api.ClipboardQuery{Text: "draft"})
if err != nil { return nil, err }
var handles []string
for _, item := range items { handles = append(handles, item.ID) }
return ctx.Clipboard().Remove(handles)`)
	if !result.Failed || f.history.Len() != 2 {
		t.Fatalf("result %+v, %d items left; want both kept", result, f.history.Len())
	}
	contains(t, result.Text, "nothing was deleted")
}
