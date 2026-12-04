package extview

import (
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/search"
)

func TestRowActionsDescribeWhatTheyActOnBeyondTheTitle(t *testing.T) {
	rowWith := func(primary api.Action) search.Item {
		item := api.Item{ID: "fire", Title: "Fire", Primary: &primary}
		return NewSession(Deps{}, "acme.emoji", api.ListView("Emoji", item)).row(item)
	}
	descriptor := func(primary api.Action) string {
		action, ok := rowWith(primary).DefaultAction()
		if !ok {
			t.Fatal("the row has no default action")
		}
		return action.Payload
	}
	copyA := descriptor(api.CopyText("Copy", "A", false))
	if copyA == "" || copyA != descriptor(api.CopyText("Copy", "A", false)) {
		t.Fatalf("the same copy is not described the same way: %q", copyA)
	}
	for name, changed := range map[string]api.Action{
		"copy text":  api.CopyText("Copy", "B", false),
		"paste text": api.PasteText("Copy", "A"),
		"run args":   api.Run("copy", "Copy", map[string]string{"text": "B"}),
	} {
		if descriptor(changed) == copyA {
			t.Errorf("%s: a changed action under the same title kept its descriptor", name)
		}
	}
	runA, runB := descriptor(api.Run("copy", "Copy", map[string]string{"text": "A"})), descriptor(api.Run("copy", "Copy", map[string]string{"text": "B"}))
	if runA == runB {
		t.Fatal("run arguments are not part of the descriptor")
	}
}

// A grid with a category filter, as Emoji & Symbols has, adds the filter's steps to every row. Every action of such a row
// must be described, or the palette refuses Enter after the grid resends the same rows.
func TestEveryActionOfARowInAFilteredViewIsDescribed(t *testing.T) {
	log := &invokeLog{results: map[string]api.Result{"filter": {}}}
	primary := api.PasteText("Paste Fire", "🔥")
	item := api.Item{ID: "fire", Title: "Fire", Primary: &primary, Actions: []api.Action{api.CopyText("Copy Fire", "🔥", false)}}
	view := notesWithFilter
	view.Items = []api.Item{item}
	session := NewSession(log.deps(fake.NewFS()), "acme.emoji", view)
	session.listPage()
	first, again := session.row(item).Actions, session.row(item).Actions
	if len(first) < 4 {
		t.Fatalf("row actions = %d, want its own and the filter's steps", len(first))
	}
	for i, action := range first {
		if action.Payload == "" || action.Payload != again[i].Payload {
			t.Errorf("%q is not described the same way on a resend: %q then %q", action.Title, action.Payload, again[i].Payload)
		}
	}
}
