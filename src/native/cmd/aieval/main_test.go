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

func TestAReusedCallIDIsAdmittedOncePerCallThatReachedThePolicy(t *testing.T) {
	policy := &dryRunPolicy{}
	admitted := toolCall("same", codemode.ToolName, `{"code":"return ctx.Shortcuts().List(), nil"}`)
	rejectedByValidation := toolCall("same", codemode.ToolName, `{"code":`)
	policy.Decide(admitted, agent.Tool{})
	calls := policy.recordAttempts([]backend.ToolCall{rejectedByValidation, admitted})
	if calls[0].ReachedPolicy || !calls[1].ReachedPolicy {
		t.Fatalf("admission followed the ID, not the call: %+v", calls)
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
