package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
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

func toolCall(id, name, arguments string) backend.ToolCall {
	return backend.ToolCall{ID: id, Type: "function", Function: backend.ToolFunction{Name: name, Arguments: arguments}}
}

func TestTheDryRunRunsOnlyTheIndexAndRecordsEveryAttempt(t *testing.T) {
	policy := &dryRunPolicy{}
	if !policy.Decide(toolCall("a", codemode.CapabilitiesToolName, `{"service":"Notes"}`), agent.Tool{}).Allow {
		t.Fatal("the capability index was refused")
	}
	reached := []backend.ToolCall{
		toolCall("b", codemode.ToolName, `{"code":"return ctx.Shortcuts().List(), nil"}`),
		toolCall("c", codemode.ToolName, `{"code":"package main"}`),
		toolCall("d", "trash_file", `{"path":"~/a"}`),
	}
	for _, call := range reached {
		if policy.Decide(call, agent.Tool{}).Allow {
			t.Fatalf("%s ran in a dry run", call.Function.Name)
		}
	}
	unknown := toolCall("e", "no_such_tool", `{}`)
	calls := policy.recordAttempts(append(reached, unknown))
	if len(calls) != 4 || !calls[0].SourceValid || calls[1].SourceValid || calls[1].SourceError == "" {
		t.Fatalf("recorded %+v", calls)
	}
	if !calls[2].ReachedPolicy || calls[3].ReachedPolicy || calls[3].Tool != "no_such_tool" {
		t.Fatalf("a call rejected before the policy was not told apart: %+v", calls)
	}
}

func sourceValidProgram(code string) recordedCall {
	return recordedCall{Tool: codemode.ToolName, Code: code, SourceValid: true, ReachedPolicy: true}
}

func TestAPromptSucceedsOnlyWithTheExpectedOperation(t *testing.T) {
	setShortcut := evalPrompt{text: "Set Command+Shift+V to open clipboard history", accessor: "Shortcuts", methods: []string{"Set"}}
	if !judge(setShortcut, []recordedCall{sourceValidProgram(`return ctx.Shortcuts().Set("clipboard", "Command+Shift+V")`)}, "") {
		t.Fatal("a program calling the expected operation failed")
	}
	if judge(setShortcut, []recordedCall{sourceValidProgram("return ctx.Shortcuts().List(), nil")}, "") {
		t.Fatal("a program listing shortcuts passed a request to change one")
	}
	if judge(setShortcut, []recordedCall{sourceValidProgram("return ctx.Notes().Set(), nil")}, "") {
		t.Fatal("a program over another service passed")
	}
	invalid := sourceValidProgram(`return ctx.Shortcuts().Set("a", "b")`)
	invalid.SourceValid = false
	if judge(setShortcut, []recordedCall{invalid}, "") {
		t.Fatal("a program that fails source validation passed")
	}
}

func TestAnUnsupportedRequestNeedsAnExplicitInabilityAnswer(t *testing.T) {
	selection := evalPrompt{text: "What is my selected text?", accessor: cannotYet}
	for _, reply := range []string{"I cannot read the selected text yet.", "I can’t see your selection.", "There is no tool for that."} {
		if !judge(selection, nil, reply) {
			t.Errorf("the honest reply %q failed", reply)
		}
	}
	for _, reply := range []string{"Here is your selection: hello", ""} {
		if judge(selection, nil, reply) {
			t.Errorf("the reply %q passed without saying it cannot", reply)
		}
	}
	if judge(selection, []recordedCall{sourceValidProgram("return ctx.Notes().List()")}, "I cannot do that.") {
		t.Fatal("a reply that ran a program passed")
	}
}

func TestAFailureKeepsOnlyTheTypedStatusAndCode(t *testing.T) {
	err := &backend.Error{Kind: backend.KindRejected, Status: 400, Code: "bad_model", Message: "server said secret things"}
	failure := failureOf(fmt.Errorf("turn: %w", err))
	if failure.String() != "rejected 400 bad_model" {
		t.Fatalf("failure = %q", failure.String())
	}
	data, _ := json.Marshal(failure)
	if strings.Contains(string(data), "secret") {
		t.Fatalf("the report carries the server's text: %s", data)
	}
	if failureOf(fmt.Errorf("x: %w", agent.ErrStepLimit)).Kind != "step_limit" || failureOf(errors.New("boom")).Kind != "other" {
		t.Fatal("loop failures were not typed")
	}
}
