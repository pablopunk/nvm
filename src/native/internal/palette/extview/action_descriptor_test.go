package extview

import (
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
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
