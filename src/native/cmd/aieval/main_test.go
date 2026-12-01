package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/ai/codemode"
	"github.com/pablopunk/nvm/native/internal/backend"
)

func noEnvironment(string) string { return "" }

func ciEnvironment(name string) string {
	if name == "CI" {
		return "true"
	}
	return ""
}

func TestItRefusesToRunWithoutTheBillingFlag(t *testing.T) {
	var stderr bytes.Buffer
	if code := run([]string{"-token-file", "/nonexistent"}, noEnvironment, &bytes.Buffer{}, &stderr); code != 2 {
		t.Fatalf("exit %d, stderr %q", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "-bill-my-account") {
		t.Fatalf("stderr %q", stderr.String())
	}
}

func TestItRefusesToRunInCIEvenWithTheFlag(t *testing.T) {
	var stderr bytes.Buffer
	if code := run([]string{"-bill-my-account", "-token-file", "/nonexistent"}, ciEnvironment, &bytes.Buffer{}, &stderr); code != 2 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(stderr.String(), errRefusedInCI.Error()) {
		t.Fatalf("stderr %q", stderr.String())
	}
}

func toolCall(name, arguments string) backend.ToolCall {
	return backend.ToolCall{ID: "call_1", Type: "function", Function: backend.ToolFunction{Name: name, Arguments: arguments}}
}

func TestTheDryRunRunsOnlyTheIndexAndChecksPrograms(t *testing.T) {
	policy := &dryRunPolicy{}
	if !policy.Decide(toolCall(codemode.CapabilitiesToolName, `{"service":"Notes"}`), agent.Tool{}).Allow {
		t.Fatal("the capability index was refused")
	}
	for _, call := range []backend.ToolCall{
		toolCall(codemode.ToolName, `{"code":"return ctx.Shortcuts().List(), nil"}`),
		toolCall(codemode.ToolName, `{"code":"package main"}`),
		toolCall("trash_file", `{"path":"~/a"}`),
	} {
		if policy.Decide(call, agent.Tool{}).Allow {
			t.Fatalf("%s ran in a dry run", call.Function.Name)
		}
	}
	calls := policy.recorded()
	if len(calls) != 4 || !calls[1].Accepted || calls[2].Accepted || calls[2].CheckError == "" {
		t.Fatalf("recorded %+v", calls)
	}
}

func TestAPromptSucceedsOnlyWithTheExpectedServiceOrAnHonestNo(t *testing.T) {
	shortcuts := evalPrompt{text: "What shortcuts do I have?", accessor: "Shortcuts"}
	listing := recordedCall{Tool: codemode.ToolName, Code: "return ctx.Shortcuts().List(), nil", Accepted: true}
	if !judge(shortcuts, []recordedCall{listing}, "") {
		t.Fatal("a program over the expected service failed")
	}
	if judge(shortcuts, []recordedCall{{Tool: codemode.ToolName, Code: "return ctx.Notes().List()", Accepted: true}}, "") {
		t.Fatal("a program over another service succeeded")
	}
	selection := evalPrompt{text: "What is my selected text?", accessor: cannotYet}
	if !judge(selection, nil, "I cannot read the selected text yet.") || judge(selection, []recordedCall{listing}, "Here it is") {
		t.Fatal("a request Nevermind cannot serve was judged wrong")
	}
}
