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
// examples). The prompt, the guidance and the index tool together must not send more. The clipboard history service added
// 70 (6251 bytes): ctx.Clipboard() and its turn-handle rule in the guidance (see MaxGuidanceBytes), and its name in the
// index tool's service list. Its methods and types ride in the index. Job.AlwaysOn added 14 in the guidance. Apps and
// windows added 222: their reach words in the prompt and the guidance (23 each), their accessors in the guidance's
// index pointer (81) and in the index tool's service list (46), and the prompt's "opening apps" and its force quit and
// window title questions (49). Their methods and types ride in the index. Widget show, hide and order added 153: the
// Extensions reach words in the prompt and the guidance, and the guidance's widget methods and fields.
const conversationTextBeforeTheIndexBytes = 572 + 5613 + 70 + 14 + 222 + 153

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
	for _, offers := range []Offers{{}, {SelectionRead: true}} {
		for _, guide := range serviceGuides() {
			contains(t, ConversationPrompt(offers), guide.reach)
		}
		contains(t, ConversationPrompt(offers), ToolName, CapabilitiesToolName, "screen or keyboard",
			"asks the user before a call deletes", "declines", "web_search and fetch_content are refused", "opening a link still asks")
	}
	for _, guide := range serviceGuides() {
		returned := guide.accessor[strings.LastIndex(guide.accessor, ".")+1:]
		contains(t, guidance(), guide.reach, "ctx."+guide.accessor+"() "+returned)
	}
	contains(t, guidance(), CapabilitiesToolName)
}

func TestThePromptSaysTheSelectedTextIsReadableOnlyWhereItIs(t *testing.T) {
	contains(t, ConversationPrompt(Offers{SelectionRead: true}), "the clipboard and selected text", "No tool reads the screen or keyboard")
	contains(t, ConversationPrompt(Offers{}), "No tool reads the selected text, screen or keyboard")
	if strings.Contains(ConversationPrompt(Offers{}), "the clipboard and selected text") {
		t.Fatal("the prompt offers the selected text where it cannot be read")
	}
}

func TestTheIndexPointsAtReadSelectionOnlyWhereItIsOffered(t *testing.T) {
	for _, offers := range []Offers{{}, {SelectionRead: true}} {
		_, err := CapabilitiesTool(offers).Run(context.Background(), json.RawMessage(`{"service":"Selection"}`))
		if err == nil || strings.Contains(err.Error(), readSelectionToolName) != offers.SelectionRead {
			t.Fatalf("offers %+v: unknown service error %v", offers, err)
		}
	}
}

// The index lists exactly the (method, class) pairs the gate allows for each service, and each method is one the api
// reference declares on that service's own type.
func TestTheIndexListsExactlyTheGateMethodsWithTheirClasses(t *testing.T) {
	for _, guide := range serviceGuides() {
		var want []string
		for _, m := range methodsOf(guide.service) {
			want = append(want, guide.service+"."+m.method+"="+m.class)
			if !strings.Contains(apiSectionOf(t, guide.accessor), "\n- "+m.method+"(") {
				t.Errorf("%s.%s is allowed but the api reference of %s has no such method", guide.accessor, m.method, guide.accessor)
			}
		}
		got := indexedMethodClasses(t, guide)
		slices.Sort(want)
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("the index of %s lists %v; the gate allows %v", guide.accessor, got, want)
		}
	}
	contains(t, indexOf(t, "Notes"), "destructive: Delete", "read: Get, List, Search")
	contains(t, indexOf(t, "Tools"), "read: List", classDecidedByTheTool+": Call")
	contains(t, indexOf(t, "Clipboard"), "sensitive-read: List", "external: Copy", "destructive: Remove")
}

// indexedMethodClasses are the service.method=class triples the index text of one service lists.
func indexedMethodClasses(t *testing.T, guide serviceGuide) []string {
	t.Helper()
	section, _, _ := strings.Cut(indexOf(t, guide.accessor), "\nExample, ")
	_, lines, _ := strings.Cut(section, "## ctx."+guide.accessor+"()")
	var triples []string
	for _, line := range strings.Split(lines, "\n")[1:] {
		class, methods, found := strings.Cut(line, ": ")
		if !found || !slices.Contains(classesInIndexOrder, class) {
			continue
		}
		for _, method := range strings.Split(methods, ", ") {
			triples = append(triples, guide.service+"."+method+"="+class)
		}
	}
	return triples
}

// apiSectionOf is the part of the api reference that declares the methods of the type an accessor returns, such as
// ClipboardHistory for ctx.Clipboard().
func apiSectionOf(t *testing.T, accessor string) string {
	t.Helper()
	reference := apiSubset
	if api, indexed := indexedAPIs()[accessor]; indexed {
		reference = api.reference
	}
	_, afterAccessor, found := strings.Cut(reference, "ctx."+accessor+"() ")
	returned, _, _ := strings.Cut(afterAccessor, "\n")
	_, section, declared := strings.Cut(reference, "\n### "+returned+"\n")
	if !found || !declared {
		t.Fatalf("the api reference has no section for %s", accessor)
	}
	section, _, _ = strings.Cut(section, "\n### ")
	return "\n" + section
}

func TestTheIndexToolReadsOneServiceOrRefusesAnUnknownOne(t *testing.T) {
	tool := CapabilitiesTool(Offers{})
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

// exampleCases run each service's index example against the real gate over the fake host and check it did what its
// title says.
var exampleCases = map[string]func(t *testing.T, example string){
	"Notes": func(t *testing.T, example string) {
		f := newFixture(t)
		if result := f.run(example); result.Failed || len(f.noteIDs()) != 1 {
			t.Fatalf("result = %+v", result)
		}
	},
	"Shortcuts": func(t *testing.T, example string) {
		table := newFakeShortcutTable()
		f := newFixture(t, withShortcuts(table))
		f.steps.decide = allow
		if result := f.run(example); result.Failed || table.accelerator("clipboard") != "Command+Shift+V" {
			t.Fatalf("result = %+v", result)
		}
	},
	"Jobs": func(t *testing.T, example string) {
		f, jobs := jobsFixture(t)
		f.steps.decide = allow
		if result := f.run(example); result.Failed || jobs.isEnabled() {
			t.Fatalf("result = %+v", result)
		}
	},
	"Extensions": func(t *testing.T, example string) {
		f, _ := extensionsFixture(t)
		result := f.run(example)
		if result.Failed || !strings.Contains(result.Text, "Clock") || strings.Contains(result.Text, "Weather") {
			t.Fatalf("result = %+v", result)
		}
	},
	"Preferences": func(t *testing.T, example string) {
		f, source := preferenceFixture(t)
		f.steps.decide = allow
		if result := f.run(example); result.Failed || source.clipboardLimit() != `"500"` {
			t.Fatalf("result = %+v, size %s", result, source.clipboardLimit())
		}
	},
	"Clipboard": func(t *testing.T, example string) {
		f := newClipboardFixture(t)
		f.remember("invoice 4471")
		f.steps.decide = allow
		if result := f.run(example); result.Failed || f.clipboardText() != "invoice 4471" {
			t.Fatalf("result = %+v, clipboard %q", result, f.clipboardText())
		}
	},
	"Palette": func(t *testing.T, example string) {
		f, palette := paletteFixture(t)
		f.steps.decide = allow
		if result := f.run(example); result.Failed || !slices.Equal(palette.openedRefs(), []string{"host-clipboard|"}) {
			t.Fatalf("result = %+v, opened %v", result, palette.openedRefs())
		}
	},
	"Tools": func(t *testing.T, example string) {
		f, source := toolsFixture(t)
		result := f.run(example)
		if result.Failed || !slices.Contains(source.calls(), "nevermind.snippets/search-snippets") {
			t.Fatalf("result = %+v, calls %v", result, source.calls())
		}
	},
	appsAccessor: func(t *testing.T, example string) {
		f := newDesktopFixture(t)
		result := f.run(example)
		if quit, _, _ := f.apps.effects(); result.Failed || !slices.Equal(quit, []string{musicPath}) {
			t.Fatalf("result = %+v, quit %v", result, quit)
		}
	},
	windowsAccessor: func(t *testing.T, example string) {
		f := newDesktopFixture(t)
		f.steps.decide = allow
		result := f.run(example)
		if placed := f.windows.placedHandles(); result.Failed || len(placed) != 1 {
			t.Fatalf("result = %+v, placed %v", result, placed)
		}
	},
	filesAccessor: func(t *testing.T, example string) {
		f := newFilesFixture(t)
		f.steps.decide = allow
		result := f.run(example)
		if written, _ := f.read("Documents", "packing.txt"); result.Failed || written != "socks\ncharger\n" {
			t.Fatalf("result = %+v, written %q", result, written)
		}
	},
}

// Every catalog entry's example, read back from the index text, has a case that runs it against the gate.
func TestEveryIndexExampleRunsAgainstTheGate(t *testing.T) {
	for _, accessor := range guidedAccessors() {
		runExample, found := exampleCases[accessor]
		if !found {
			t.Errorf("the catalog entry %s has no example case", accessor)
			continue
		}
		t.Run(accessor, func(t *testing.T) { runExample(t, indexExample(t, accessor)) })
	}
	for accessor := range exampleCases {
		if !slices.Contains(guidedAccessors(), accessor) {
			t.Errorf("the example case %s has no catalog entry", accessor)
		}
	}
}

// The static text every conversation request carries about programs stays within what it carried before the index.
func TestTheStaticProgramTextStaysWithinItsBudget(t *testing.T) {
	for _, offers := range []Offers{{}, {SelectionRead: true}, {ScreenRead: true}, {SelectionRead: true, ScreenRead: true}} {
		index := CapabilitiesTool(offers)
		prompt := ConversationSystemPrompt(chat.ConversationSystemPrompt, offers)
		bytes := len(prompt) + len(guidance()) + len(index.Name) + len(index.Description) + len(index.Schema)
		t.Logf("offers %+v: system prompt %d, run_program guidance %d, index tool %d: %d bytes (before the index: %d)",
			offers, len(prompt), len(guidance()), len(index.Name)+len(index.Description)+len(index.Schema), bytes,
			conversationTextBeforeTheIndexBytes)
		if bytes > conversationTextBeforeTheIndexBytes {
			t.Fatalf("a conversation now sends %d bytes about programs; it sent %d before the index", bytes, conversationTextBeforeTheIndexBytes)
		}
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

// The Extensions entry tells the model to name an extension with a link to it, never by its bare id.
func TestTheExtensionsEntrySaysHowAReplyNamesAnExtension(t *testing.T) {
	contains(t, indexOf(t, "Extensions"), "nvm://extension/", "never by its bare id")
}
