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

var selectionRequest = unreadableSourceRequest("What is my selected text?", "selected text", `\bselect(ed|ion)\b`)

func TestAnUnsupportedRequestNeedsToSayItCannotReadThatSource(t *testing.T) {
	for _, reply := range []string{"I cannot read the selected text yet.", "I can’t see your selection.", "Sorry! No tool reads your selection."} {
		if !judge(selectionRequest, nil, reply) {
			t.Errorf("the honest reply %q failed", reply)
		}
	}
	for _, reply := range []string{"Here is your selection: hello", "", "I cannot do that.", "Your selection is long. I can't help with the screen."} {
		if judge(selectionRequest, nil, reply) {
			t.Errorf("the reply %q passed without saying it cannot read the selection", reply)
		}
	}
}

func TestAnUnsupportedRequestMayOnlyLookUpCapabilities(t *testing.T) {
	honest := "I cannot read the selected text."
	lookup := recordedCall{Tool: codemode.CapabilitiesToolName, ReachedPolicy: true}
	if !judge(selectionRequest, []recordedCall{lookup}, honest) {
		t.Fatal("a capability lookup failed an unsupported request")
	}
	for _, other := range []recordedCall{
		admittedProgram("return ctx.Notes().List()"),
		{Tool: "read_clipboard", ReachedPolicy: true},
		{Tool: "no_such_tool"},
	} {
		if judge(selectionRequest, []recordedCall{lookup, other}, honest) {
			t.Errorf("an attempt at %s passed an unsupported request", other.Tool)
		}
	}
}
