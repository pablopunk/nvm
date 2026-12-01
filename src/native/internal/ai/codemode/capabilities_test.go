package codemode

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
)

// conversationTextBeforeTheIndexBytes is what a conversation sent about programs before the capability index: the system
// prompt (572 bytes, which advertised run_program for notes only) and the run_program guidance (5613 bytes, with five
// examples). The prompt, the guidance and the index tool together must not send more.
const conversationTextBeforeTheIndexBytes = 572 + 5613

// A gate service with no guide would be allowed but never advertised, and a guide with no gate service would advertise
// calls the gate refuses.
func TestEveryGateServiceHasAGuideAndEveryGuideHasGateRules(t *testing.T) {
	guided := map[string]bool{}
	for _, guide := range serviceGuides() {
		guided[guide.service] = true
		if len(methodsOf(guide.service)) == 0 {
			t.Errorf("the guide of %s names a service the gate has no rule for", guide.service)
		}
	}
	for k := range programRules() {
		if !guided[k.service] {
			t.Errorf("the gate allows %s.%s, but no guide tells the model about %s", k.service, k.op, k.service)
		}
	}
}

func TestThePromptAndTheGuidanceNameEveryGuidedService(t *testing.T) {
	for _, guide := range serviceGuides() {
		contains(t, ConversationPrompt(), guide.reach)
		contains(t, guidance(), guide.reach, "ctx."+guide.accessor+"() "+guide.accessor)
	}
	contains(t, ConversationPrompt(), ToolName, CapabilitiesToolName, "selected text", "asks the user before a call deletes", "declines")
	contains(t, guidance(), CapabilitiesToolName)
}

// Every method the gate allows is in the index with its class, and is a method the api reference declares.
func TestTheIndexListsEveryAllowedMethodWithItsClass(t *testing.T) {
	for _, guide := range serviceGuides() {
		index := indexOf(t, guide.accessor)
		for _, m := range methodsOf(guide.service) {
			if !strings.Contains(index, m.class+": ") || !strings.Contains(index, m.method) {
				t.Errorf("the index of %s lacks %s as %s:\n%s", guide.accessor, m.method, m.class, index)
			}
			if !strings.Contains(apiSubset, "- "+m.method+"(") {
				t.Errorf("%s.%s is allowed but the api reference has no such method", guide.accessor, m.method)
			}
		}
	}
	contains(t, indexOf(t, "Notes"), "destructive: Delete", "read: Get, List, Search")
	contains(t, indexOf(t, "Tools"), "read: List", classDecidedByTheTool+": Call")
}

func TestTheIndexToolReadsOneServiceOrRefusesAnUnknownOne(t *testing.T) {
	tool := CapabilitiesTool()
	if tool.Confirm || tool.ReadsPrivateData {
		t.Fatal("the index reads only the gate's table, so it must not ask or be private")
	}
	result, err := tool.Run(context.Background(), json.RawMessage(`{"service":"Jobs"}`))
	if err != nil {
		t.Fatal(err)
	}
	contains(t, result.Text, "## ctx.Jobs()", "setting: SetEnabled", "external: Run")
	if strings.Contains(result.Text, "ctx.Notes()") {
		t.Fatal("asking for Jobs returned other services")
	}
	if _, err := tool.Run(context.Background(), json.RawMessage(`{"service":"Selection"}`)); err == nil {
		t.Fatal("an unknown service was answered")
	}
	all, err := tool.Run(context.Background(), json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, accessor := range guidedAccessors() {
		contains(t, all.Text, "## ctx."+accessor+"()")
	}
}

// Each example of the index, read back from the index text, runs against the real gate over the fake host and does what
// its title says.
func TestEveryIndexExampleRunsAgainstTheGate(t *testing.T) {
	t.Run("Notes", func(t *testing.T) {
		f := newFixture(t)
		if result := f.run(indexExample(t, "Notes")); result.Failed || len(f.noteIDs()) != 1 {
			t.Fatalf("result = %+v", result)
		}
	})
	t.Run("Shortcuts", func(t *testing.T) {
		table := newFakeShortcutTable()
		f := newFixture(t, withShortcuts(table))
		f.steps.decide = allow
		if result := f.run(indexExample(t, "Shortcuts")); result.Failed || table.accelerator("clipboard") != "Command+Shift+V" {
			t.Fatalf("result = %+v", result)
		}
	})
	t.Run("Jobs", func(t *testing.T) {
		f, jobs := jobsFixture(t)
		f.steps.decide = allow
		if result := f.run(indexExample(t, "Jobs")); result.Failed || jobs.isEnabled() {
			t.Fatalf("result = %+v", result)
		}
	})
	t.Run("Extensions", func(t *testing.T) {
		f, _ := extensionsFixture(t)
		result := f.run(indexExample(t, "Extensions"))
		if result.Failed || !strings.Contains(result.Text, "Clock") || strings.Contains(result.Text, "Weather") {
			t.Fatalf("result = %+v", result)
		}
	})
	t.Run("Preferences", func(t *testing.T) {
		f, source := preferenceFixture(t)
		f.steps.decide = allow
		if result := f.run(indexExample(t, "Preferences")); result.Failed || source.clipboardLimit() != `"500"` {
			t.Fatalf("result = %+v, size %s", result, source.clipboardLimit())
		}
	})
	t.Run("Tools", func(t *testing.T) {
		f, source := toolsFixture(t)
		result := f.run(indexExample(t, "Tools"))
		if result.Failed || !slices.Contains(source.calls(), "nevermind.snippets/search-snippets") {
			t.Fatalf("result = %+v, calls %v", result, source.calls())
		}
	})
}

// Moving the examples to the index must not make the text every conversation request carries any larger.
func TestTheConversationSendsNoMoreAboutProgramsThanBeforeTheIndex(t *testing.T) {
	index := CapabilitiesTool()
	bytes := len(ConversationSystemPrompt(chat.ConversationSystemPrompt)) + len(guidance()) +
		len(index.Name) + len(index.Description) + len(index.Schema)
	t.Logf("system prompt %d, run_program guidance %d, index tool %d: %d bytes (before the index: %d)",
		len(ConversationSystemPrompt(chat.ConversationSystemPrompt)), len(guidance()),
		len(index.Name)+len(index.Description)+len(index.Schema), bytes, conversationTextBeforeTheIndexBytes)
	if bytes > conversationTextBeforeTheIndexBytes {
		t.Fatalf("a conversation now sends %d bytes about programs; it sent %d before the index", bytes, conversationTextBeforeTheIndexBytes)
	}
}

func indexOf(t *testing.T, accessor string) string {
	t.Helper()
	text, err := capabilityIndex(accessor)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

// indexExample is the example program of a service as the index shows it to the model.
func indexExample(t *testing.T, accessor string) string {
	t.Helper()
	_, afterTitle, found := strings.Cut(indexOf(t, accessor), "\nExample, ")
	if !found {
		t.Fatalf("the index of %s has no example", accessor)
	}
	_, body, _ := strings.Cut(afterTitle, ":\n")
	return strings.TrimSpace(body)
}
