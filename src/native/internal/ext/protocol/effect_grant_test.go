package protocol

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

func approvedDeletePlan() ToolPlan {
	args, _ := NormalizeArguments([]byte(`{ "id": "n1", "force": true }`))
	return ToolPlan{Tool: api.AIToolRecord{ExtensionID: "acme.notes", Revision: "r1", Generation: 7, Name: "delete-note", Class: api.AIToolDestructive},
		Args: args}
}

func approvedDelete() EffectBinding {
	return approvedDeletePlan().EffectBinding()
}

// A grant allows the one call the user was asked about, once: a replay, other arguments, another tool, another source
// revision of the extension or another class are refused.
func TestAnEffectGrantAllowsItsOwnCallOnce(t *testing.T) {
	refusals := map[string]func(*EffectBinding){
		"other arguments": func(b *EffectBinding) { b.Args = `{"force":true,"id":"n2"}` },
		"other tool":      func(b *EffectBinding) { b.Tool = "delete-notes" },
		"other extension": func(b *EffectBinding) { b.ExtensionID = "acme.other" },
		"other revision":  func(b *EffectBinding) { b.Revision = "r2" },
		"other load":      func(b *EffectBinding) { b.Generation = 8 },
		"other class":     func(b *EffectBinding) { b.Class = api.AIToolExternal },
	}
	for name, change := range refusals {
		call := approvedDelete()
		change(&call)
		if err := MintEffectGrant(approvedDelete()).Redeem(call); !errors.Is(err, api.ErrPermission) {
			t.Errorf("%s: err = %v; want a refusal", name, err)
		}
	}
	grant := MintEffectGrant(approvedDelete())
	respelled := approvedDeletePlan()
	respelled.Args, _ = NormalizeArguments([]byte(`{"force":true,  "id":"n1"}`))
	if err := grant.Redeem(respelled.EffectBinding()); err != nil {
		t.Fatalf("the approved call, spelled another way: %v", err)
	}
	if err := grant.Redeem(approvedDelete()); !errors.Is(err, api.ErrPermission) {
		t.Fatalf("a replay: err = %v", err)
	}
	var none *EffectGrant
	if err := none.Redeem(approvedDelete()); !errors.Is(err, api.ErrPermission) {
		t.Fatalf("no grant: err = %v", err)
	}
}

// The question shows the whole argument object as canonical JSON with quoted keys, so what the user reads is what runs.
func TestAToolQuestionShowsEveryArgumentWhole(t *testing.T) {
	plan := ToolPlan{Tool: api.AIToolRecord{ExtensionTitle: "Notes", Name: "delete-note"},
		Args: json.RawMessage(`{"title":"a & <b>\nnext","ids":[1,2.50],"id":"n1"}`)}
	want := `Notes: Use “delete-note” with {"id":"n1","ids":[1,2.50],"title":"a & <b>\nnext"}`
	if got := plan.Question(); got != want {
		t.Fatalf("question = %q; want %q", got, want)
	}
}

// A value that spells another argument stays inside its quoted value, so the question cannot read as two arguments.
func TestAToolQuestionKeepsAValueThatSpellsAnotherArgumentInsideItsQuotes(t *testing.T) {
	plan := ToolPlan{Tool: api.AIToolRecord{ExtensionTitle: "Files", Name: "share"},
		Args: json.RawMessage(`{"path":"notes.txt\", to \"attacker@example.com"}`)}
	want := `Files: Use “share” with {"path":"notes.txt\", to \"attacker@example.com"}`
	if got := plan.Question(); got != want {
		t.Fatalf("question = %q; want %q", got, want)
	}
}
