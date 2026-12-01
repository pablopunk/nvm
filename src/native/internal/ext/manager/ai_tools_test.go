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
	host := NewAIToolHost(func() AIToolSource { return h.m })
	plan, err := host.Plan("acme.tools", "echo", json.RawMessage(`{"text":"hi"}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := h.m.Disable("acme.tools"); err != nil {
		t.Fatal(err)
	}
	if tools := h.m.DeclaredAITools(); len(tools) != 0 {
		t.Fatalf("a disabled extension offers %+v", tools)
	}
	if _, err := host.Plan("acme.tools", "echo", json.RawMessage(`{"text":"hi"}`)); !errors.Is(err, api.ErrInvalidInput) {
		t.Fatalf("err = %v; want the tool refused as unknown", err)
	}
	if _, err := host.Dispatch(context.Background(), plan, protocol.MintEffectGrant(plan.EffectBinding())); err == nil {
		t.Fatal("a plan of an extension turned off since ran")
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
		`{"text":"line one\nline <two>"}`: `Tools fixture: Use “echo” with {"text":"line one\nline <two>"}`,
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
	plan, _ := host.Plan("acme.tools", "echo", json.RawMessage(`{"text":"hi"}`))
	outcome, err := host.Dispatch(ctx, plan, protocol.MintEffectGrant(plan.EffectBinding()))
	if err != nil || string(outcome.Data) != `{"described":0,"text":"hi"}` {
		t.Fatalf("result = %s, %v; the extension ran before consent", outcome.Data, err)
	}
	if !outcome.Private {
		t.Fatal("a folder extension's tool result is not private")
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
	if _, err := host.Dispatch(ctx, plan, nil); !errors.Is(err, api.ErrPermission) {
		t.Fatalf("no grant: err = %v", err)
	}
	other := plan.EffectBinding()
	other.Tool = "echo"
	if _, err := host.Dispatch(ctx, plan, protocol.MintEffectGrant(other)); !errors.Is(err, api.ErrPermission) {
		t.Fatalf("a grant of another call: err = %v", err)
	}
	grant := protocol.MintEffectGrant(plan.EffectBinding())
	if _, err := host.Dispatch(ctx, plan, grant); err != nil {
		t.Fatalf("the granted call: %v", err)
	}
	if _, err := host.Dispatch(ctx, plan, grant); !errors.Is(err, api.ErrPermission) {
		t.Fatalf("a replayed grant: err = %v", err)
	}
}

// A reload of the extension between the question and the dispatch refuses the plan the user answered, even on a
// grant of that plan and with the same source: the dispatch checks the load it captures the runtime of.
func TestAReloadBetweenTheQuestionAndTheDispatchRefusesThePlan(t *testing.T) {
	h := toolsHarness(t)
	host := NewAIToolHost(func() AIToolSource { return h.m })
	plan, err := host.Plan("acme.tools", "reset-count", nil)
	if err != nil {
		t.Fatal(err)
	}
	grant := protocol.MintEffectGrant(plan.EffectBinding())
	contents := fixtureContents(t, "acme.tools")
	contents["main.go"] = append(contents["main.go"], []byte("\n// reloaded\n")...)
	if err := h.m.Install("acme.tools", contents, true); err != nil {
		t.Fatalf("reinstall: %v", err)
	}
	h.waitRunning("acme.tools")
	ctx, cancel := context.WithTimeout(context.Background(), waitTimeout)
	defer cancel()
	if _, err := host.Dispatch(ctx, plan, grant); !errors.Is(err, api.ErrPermission) {
		t.Fatalf("err = %v; want the stale plan refused", err)
	}
	current, err := host.Plan("acme.tools", "reset-count", nil)
	if err != nil || current.Tool.Generation == plan.Tool.Generation {
		t.Fatalf("the reload kept load %d: %v", current.Tool.Generation, err)
	}
	earlierLoad := current
	earlierLoad.Tool.Generation = plan.Tool.Generation
	if _, err := h.m.DispatchAITool(ctx, earlierLoad); !errors.Is(err, api.ErrPermission) {
		t.Fatalf("err = %v; want a plan of an earlier load refused", err)
	}
}

// A plan whose class no longer matches the tool the extension declares is refused, even on its own grant.
func TestAClassChangeAfterThePlanRefusesIt(t *testing.T) {
	h := toolsHarness(t)
	host := NewAIToolHost(func() AIToolSource { return h.m })
	plan, err := host.Plan("acme.tools", "echo", json.RawMessage(`{"text":"hi"}`))
	if err != nil {
		t.Fatal(err)
	}
	plan.Tool.Class = api.AIToolRead
	if _, err := h.m.DispatchAITool(context.Background(), plan); !errors.Is(err, api.ErrPermission) {
		t.Fatalf("err = %v; want the plan of another class refused", err)
	}
}

// A dispatch nested in another tool's call marks its caller's private record, so the outer call's result is private.
func TestANestedPrivateDispatchMarksItsCaller(t *testing.T) {
	h := toolsHarness(t)
	host := NewAIToolHost(func() AIToolSource { return h.m })
	plan, _ := host.Plan("acme.tools", "echo", json.RawMessage(`{"text":"hi"}`))
	outer := &protocol.PrivateReads{}
	ctx, cancel := context.WithTimeout(protocol.WithPrivateReads(context.Background(), outer), waitTimeout)
	defer cancel()
	if _, err := host.Dispatch(ctx, plan, protocol.MintEffectGrant(plan.EffectBinding())); err != nil {
		t.Fatal(err)
	}
	if !outer.Read() {
		t.Fatal("the nested private dispatch did not mark its caller")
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

// Ambiguous arguments are refused at any depth, and the form the host checks is the one it shows, binds and runs.
func TestAmbiguousToolArgumentsAreRefusedAndTheRestNormalizedOnce(t *testing.T) {
	for name, args := range map[string]string{
		"a key twice":              `{"id":"a","id":"b"}`,
		"keys that differ by case": `{"id":"a","ID":"b"}`,
		"nested":                   `{"id":"a","meta":{"tag":1,"Tag":2}}`,
		"in an array":              `{"id":"a","items":[{"x":1,"x":2}]}`,
	} {
		if _, err := checkAIToolArgs(nil, json.RawMessage(args)); !errors.Is(err, api.ErrInvalidInput) {
			t.Errorf("%s: err = %v; want a refusal", name, err)
		}
	}
	args, err := checkAIToolArgs(nil, json.RawMessage(` { "b": 1.50, "a": "<x>" } `))
	if err != nil || string(args) != `{"a":"<x>","b":1.50}` {
		t.Fatalf("normalized = %s, %v", args, err)
	}
}
