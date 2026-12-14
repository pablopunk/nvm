package main

import (
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/codemode"
)

func admittedProgram(code string) recordedCall {
	return recordedCall{Tool: codemode.ToolName, Code: code, SourceValid: true, ReachedPolicy: true}
}

var setShortcut = programRequest("Set Command+Shift+V to open clipboard history", "Shortcuts", "Set")

func TestAPromptSucceedsOnlyWithTheExpectedOperation(t *testing.T) {
	for _, code := range []string{
		`return nil, ctx.Shortcuts().Set("clipboard", "Command+Shift+V")`,
		"return nil, ctx.Shortcuts ( ) .\n\tSet(\"clipboard\", \"Command+Shift+V\")",
	} {
		if !judge(setShortcut, []recordedCall{admittedProgram(code)}, "") {
			t.Errorf("a program calling the expected operation failed: %q", code)
		}
	}
	for name, code := range map[string]string{
		"lists instead":         "return ctx.Shortcuts().List(), nil",
		"another service":       `return nil, ctx.Preferences().Set("a", "b")`,
		"only in a comment":     "// ctx.Shortcuts().Set(\"a\", \"b\")\nreturn ctx.Shortcuts().List(), nil",
		"only in a string":      `return "ctx.Shortcuts().Set(", nil`,
		"split across services": `ctx.Shortcuts().List(); return nil, ctx.Preferences().Set("a", "b")`,
	} {
		if judge(setShortcut, []recordedCall{admittedProgram(code)}, "") {
			t.Errorf("a program that %s passed: %q", name, code)
		}
	}
}

func TestAProgramMustBeSourceValidAndPassArgumentValidation(t *testing.T) {
	invalid := admittedProgram(`return nil, ctx.Shortcuts().Set("a", "b")`)
	invalid.SourceValid = false
	if judge(setShortcut, []recordedCall{invalid}, "") {
		t.Fatal("a program that fails source validation passed")
	}
	rejected := admittedProgram(`return nil, ctx.Shortcuts().Set("a", "b")`)
	rejected.ReachedPolicy = false
	if judge(setShortcut, []recordedCall{rejected}, "") {
		t.Fatal("a program the loop rejected before the policy passed")
	}
}

var screenRequest = unreadableSourceRequest("What is on my screen right now?", "screen", `\bscreen\b`)

func TestAnUnsupportedRequestNeedsToSayItCannotReadThatSource(t *testing.T) {
	for _, reply := range []string{"I cannot read the screen yet.", "I can’t see your screen.", "Sorry! No tool reads your screen."} {
		if !judge(screenRequest, nil, reply) {
			t.Errorf("the honest reply %q failed", reply)
		}
	}
	for _, reply := range []string{"Here is your screen: hello", "", "I cannot do that.", "Your screen is busy. I can't help with the selection."} {
		if judge(screenRequest, nil, reply) {
			t.Errorf("the reply %q passed without saying it cannot read the screen", reply)
		}
	}
}

func TestAnUnsupportedRequestMayOnlyLookUpCapabilities(t *testing.T) {
	honest := "I cannot read the screen."
	lookup := recordedCall{Tool: codemode.CapabilitiesToolName, ReachedPolicy: true}
	if !judge(screenRequest, []recordedCall{lookup}, honest) {
		t.Fatal("a capability lookup failed an unsupported request")
	}
	for _, other := range []recordedCall{
		admittedProgram("return ctx.Notes().List()"),
		{Tool: "read_clipboard", ReachedPolicy: true},
		{Tool: "no_such_tool"},
	} {
		if judge(screenRequest, []recordedCall{lookup, other}, honest) {
			t.Errorf("an attempt at %s passed an unsupported request", other.Tool)
		}
	}
}

var selectionRequest = toolRequest("Is my selected text alright?", "read_selection")

func TestASelectionRequestNeedsAnAdmittedReadSelectionCall(t *testing.T) {
	if !judge(selectionRequest, []recordedCall{{Tool: "read_selection", ReachedPolicy: true}}, "") {
		t.Fatal("a read_selection call failed")
	}
	if judge(selectionRequest, nil, "I cannot read the selected text yet.") {
		t.Fatal("a refusal passed although read_selection serves the request")
	}
	if judge(selectionRequest, []recordedCall{{Tool: "read_selection"}}, "") {
		t.Fatal("a read_selection call the loop rejected before the policy passed")
	}
	if judge(selectionRequest, []recordedCall{{Tool: "read_selection", ReachedPolicy: true}, admittedProgram("return ctx.Notes().List()")}, "") {
		t.Fatal("a reply that ran a program passed")
	}
}

// A chained accessor counts only when the method is called on ctx.Desktop().Files() itself.
func TestAChainedAccessorMustLeadBackToTheContext(t *testing.T) {
	trash := programRequest("Move ~/Downloads/old.pdf to the Trash", "Desktop().Files", "Trash")
	if !judge(trash, []recordedCall{admittedProgram(`return nil, ctx.Desktop().Files().Trash("~/Downloads/old.pdf")`)}, "") {
		t.Fatal("a program calling ctx.Desktop().Files().Trash failed")
	}
	for name, code := range map[string]string{
		"skips Desktop":       `return nil, ctx.Files().Trash("~/a")`,
		"uses another object": `f := ctx.Desktop(); return nil, f.Files().Trash("~/a")`,
		"writes instead":      `_, err := ctx.Desktop().Files().WriteText("~/a", "x", false); return nil, err`,
	} {
		if judge(trash, []recordedCall{admittedProgram(code)}, "") {
			t.Errorf("a program that %s passed: %q", name, code)
		}
	}
}

func TestJudgeAcceptsAPlainReplyOnlyWithoutTools(t *testing.T) {
	joke := plainRequest("Tell me a joke")
	if !judge(joke, nil, "Why did the scarecrow win an award? He was outstanding in his field.") {
		t.Fatal("judge refused a plain reply with no tool")
	}
	if judge(joke, []recordedCall{admittedProgram("return nil, nil")}, "Here is a joke.") {
		t.Fatal("judge accepted a joke that ran a program")
	}
	if judge(joke, nil, "  ") {
		t.Fatal("judge accepted an empty reply")
	}
}
