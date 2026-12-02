package codemode

import (
	"os"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/builder/apiref"
)

// A change to the api that go generate did not carry here fails this test, so the model never reads a stale call. The
// subset is the guided services, so a service added to the guides without its accessor in doc.go's go:generate fails too.
func TestAPISubsetMatchesTheAPI(t *testing.T) {
	want, err := apiref.RenderSubset(os.DirFS("../../ext/api"), staticAPIAccessors())
	if err != nil {
		t.Fatal(err)
	}
	if apiSubset != want {
		t.Fatal("reference_gen.go is stale: run go generate in internal/ai/codemode")
	}
	for accessor, api := range indexedAPIs() {
		want, err := apiref.RenderSubset(os.DirFS("../../ext/api"), []string{accessor})
		if err != nil {
			t.Fatal(err)
		}
		if api.reference != want {
			t.Fatalf("the generated reference of %s is stale: run go generate in internal/ai/codemode", accessor)
		}
	}
}

// The guidance rides in every request of every conversation, so it has a size budget, not just a style.
func TestGuidanceStaysWithinItsBudget(t *testing.T) {
	text := guidance()
	t.Logf("run_program guidance: %d bytes (budget %d)", len(text), MaxGuidanceBytes)
	if len(text) > MaxGuidanceBytes {
		t.Fatalf("the guidance is %d bytes; the budget is %d", len(text), MaxGuidanceBytes)
	}
}

// A service whose reference rides in the index leaves only its accessor and its rules in every request.
func TestGuidanceLeavesAnIndexedServiceTypesToTheIndex(t *testing.T) {
	contains(t, guidance(), "ctx.Clipboard() ClipboardHistory", "List IDs and ctx.Palette() Palette Search refs are this turn's handles", CapabilitiesToolName+" gives each method's class, an example and the Clipboard, Palette and Files APIs")
	for _, typeName := range []string{"### ClipboardHistory", "### ClipboardEntry", "### ClipboardQuery"} {
		if strings.Contains(guidance(), typeName) {
			t.Fatalf("the guidance of every request carries %s", typeName)
		}
	}
}

func TestGuidanceNamesWhatAProgramMayUseAndWhatItCannot(t *testing.T) {
	contains(t, guidance(), "ctx.Notes() Notes", "Search(query string, limit int)", "CreateWith(markdown string)", "strings", "json",
		"no os, network, goroutines, channels or generics", "declines returns an error", "ctx.Jobs() Jobs",
		"ctx.Shortcuts() Shortcuts", "ctx.Extensions() Extensions", "OpenReview(id string) error", "Bindable() []ShortcutRecord", "Command+Alt+K",
		"ctx.Tools() Tools", "Call(extensionID, tool string, args any) (any, error)")
}
