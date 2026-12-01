package manager

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

func toolsHarness(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t)
	if err := h.m.Install("acme.tools", fixtureContents(t, "acme.tools"), true); err != nil {
		t.Fatalf("Install: %v", err)
	}
	h.waitRunning("acme.tools")
	return h
}

// An enabled folder extension's tools are offered with the class the host enforces: its read is raised to a sensitive
// read, and its destructive tool stays destructive.
func TestAnEnabledExtensionsToolsAreOfferedWithTheEnforcedClass(t *testing.T) {
	h := toolsHarness(t)
	classes := map[string]api.AIToolClass{}
	for _, tool := range h.m.DeclaredAITools() {
		if tool.ExtensionID == "acme.tools" {
			classes[tool.Name] = tool.Class
		}
	}
	if classes["echo"] != api.AIToolSensitiveRead || classes["reset-count"] != api.AIToolDestructive || len(classes) != 2 {
		t.Fatalf("classes = %v", classes)
	}
}

func TestADisabledExtensionsToolsAreNotOfferedOrRun(t *testing.T) {
	h := toolsHarness(t)
	if err := h.m.Disable("acme.tools"); err != nil {
		t.Fatal(err)
	}
	if tools := h.m.DeclaredAITools(); len(tools) != 0 {
		t.Fatalf("a disabled extension offers %+v", tools)
	}
	host := NewAIToolHost(func() AIToolSource { return h.m })
	_, err := host.Call(context.Background(), "acme.tools", "echo", json.RawMessage(`{"text":"hi"}`), nil)
	if !errors.Is(err, api.ErrInvalidInput) {
		t.Fatalf("err = %v; want the tool refused as unknown", err)
	}
}

// The host writes a call's question from the declaration and the checked arguments. The extension's code does not run
// and does not see the arguments before the call is allowed: the fixture's describe spy counts zero calls.
func TestPlanningAToolCallRunsNoExtensionCode(t *testing.T) {
	h := toolsHarness(t)
	host := NewAIToolHost(func() AIToolSource { return h.m })
	ctx, cancel := context.WithTimeout(context.Background(), waitTimeout)
	defer cancel()
	for args, want := range map[string]string{
		`{"text":"line one\nline <two>"}`: `Tools fixture: Use “echo” with text "line one\nline <two>"`,
		``:                                `Tools fixture: Use “reset-count” with no arguments`,
	} {
		tool := "echo"
		if args == "" {
			tool = "reset-count"
		}
		plan, err := host.Plan("acme.tools", tool, json.RawMessage(args))
		if err != nil || plan.Question() != want {
			t.Fatalf("question = %q, %v; want %q", plan.Question(), err, want)
		}
	}
	result, err := host.Call(ctx, "acme.tools", "echo", json.RawMessage(`{"text":"hi"}`), nil)
	if err != nil || string(result) != `{"described":0,"text":"hi"}` {
		t.Fatalf("result = %s, %v; the extension ran before consent", result, err)
	}
}

// A call that asks every time runs only by redeeming the grant of that exact call, once.
func TestAnAskingToolRunsOnlyOnItsOwnGrantOnce(t *testing.T) {
	h := toolsHarness(t)
	host := NewAIToolHost(func() AIToolSource { return h.m })
	ctx, cancel := context.WithTimeout(context.Background(), waitTimeout)
	defer cancel()
	plan, err := host.Plan("acme.tools", "reset-count", nil)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Tool.Revision == "" {
		t.Fatal("the plan does not name the extension's source revision")
	}
	if _, err := host.Call(ctx, "acme.tools", "reset-count", nil, nil); !errors.Is(err, api.ErrPermission) {
		t.Fatalf("no grant: err = %v", err)
	}
	other := plan.EffectBinding()
	other.Tool = "echo"
	if _, err := host.Call(ctx, "acme.tools", "reset-count", nil, protocol.MintEffectGrant(other)); !errors.Is(err, api.ErrPermission) {
		t.Fatalf("a grant of another call: err = %v", err)
	}
	grant := protocol.MintEffectGrant(plan.EffectBinding())
	if _, err := host.Call(ctx, "acme.tools", "reset-count", nil, grant); err != nil {
		t.Fatalf("the granted call: %v", err)
	}
	if _, err := host.Call(ctx, "acme.tools", "reset-count", nil, grant); !errors.Is(err, api.ErrPermission) {
		t.Fatalf("a replayed grant: err = %v", err)
	}
}

func TestToolArgumentsMustFitTheInputSchema(t *testing.T) {
	schema := json.RawMessage(`{"type":"object","properties":{"id":{"type":"string"},"limit":{"type":"integer"}},"required":["id"],"additionalProperties":false}`)
	for name, args := range map[string]string{
		"not an object": `[1]`, "missing": `{}`, "wrong type": `{"id":1}`, "fraction": `{"id":"a","limit":1.5}`, "unknown": `{"id":"a","x":1}`,
	} {
		if _, err := checkAIToolArgs(schema, json.RawMessage(args)); !errors.Is(err, api.ErrInvalidInput) {
			t.Errorf("%s: err = %v; want a refusal", name, err)
		}
	}
	if args, err := checkAIToolArgs(nil, nil); err != nil || string(args) != "{}" {
		t.Fatalf("no arguments = %s, %v; want the empty object", args, err)
	}
	if _, err := checkAIToolArgs(schema, json.RawMessage(`{"id":"a","limit":3}`)); err != nil {
		t.Fatalf("fitting arguments refused: %v", err)
	}
}
