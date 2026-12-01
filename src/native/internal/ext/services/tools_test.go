package services

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// recordingTools is a tool host with one tool of each kind that matters here, which records the plans it dispatches.
type recordingTools struct {
	ran     []string
	grants  []*protocol.EffectGrant
	planned []protocol.ToolPlan
	run     []protocol.ToolPlan
}

var toolClasses = map[string]api.AIToolClass{"forecast": api.AIToolRead, "history": api.AIToolSensitiveRead, "forget": api.AIToolDestructive}

func (r *recordingTools) List(string) []api.AIToolRecord {
	return []api.AIToolRecord{{ExtensionID: "acme.weather", Name: "forecast", Class: api.AIToolRead}}
}

func (r *recordingTools) Plan(extensionID, tool string, args json.RawMessage) (protocol.ToolPlan, error) {
	record := api.AIToolRecord{ExtensionID: extensionID, ExtensionTitle: "Weather", Name: tool, Class: toolClasses[tool]}
	plan := protocol.ToolPlan{Tool: record, Args: json.RawMessage(`{"city":"Oslo"}`)}
	r.planned = append(r.planned, plan)
	return plan, nil
}

func (r *recordingTools) Dispatch(_ context.Context, plan protocol.ToolPlan, grant *protocol.EffectGrant) (protocol.ToolOutcome, error) {
	r.ran = append(r.ran, plan.Tool.Name)
	r.grants = append(r.grants, grant)
	r.run = append(r.run, plan)
	return protocol.ToolOutcome{Data: json.RawMessage(`{"ok":true}`)}, nil
}

func serveTool(h *Handler, method, tool string) protocol.ServiceReply {
	raw, _ := json.Marshal(protocol.ToolCallArgs{ExtensionID: "acme.weather", Tool: tool})
	ctx := protocol.WithRequestMethod(context.Background(), method)
	return h.Serve(ctx, protocol.ServiceCall{CallID: 1, Service: protocol.ServiceTools, Op: protocol.OpCall, Args: raw})
}

func toolCaller(tools AIToolHost, questions *[]Question, answer bool) *Handler {
	confirm := func(_ context.Context, question Question) (bool, error) {
		*questions = append(*questions, question)
		return answer, nil
	}
	return New(Deps{Tools: tools, Confirm: confirm}, manifestFor("acme.caller", api.CapabilityTools))
}

func TestToolsNeedTheToolsCapabilityAndAPaletteRunToCall(t *testing.T) {
	tools := &recordingTools{}
	undeclared := New(Deps{Tools: tools}, manifestFor("acme.other"))
	requireCode(t, undeclared.Serve(context.Background(), protocol.ServiceCall{Service: protocol.ServiceTools, Op: protocol.OpList}), api.CodePermission, "tools")
	var questions []Question
	caller := toolCaller(tools, &questions, true)
	requireCode(t, serveTool(caller, protocol.MethodSearch, "forecast"), api.CodePermission, "palette action")
	if len(tools.ran) != 0 {
		t.Fatalf("a search ran a tool: %v", tools.ran)
	}
	mustOK(t, serveTool(caller, protocol.MethodRun, "forecast"))
	if len(questions) != 0 || len(tools.ran) != 1 || tools.grants[0] != nil {
		t.Fatalf("a read asked %v, ran %v with grants %v", questions, tools.ran, tools.grants)
	}
}

// A destructive tool asks the palette with the host's own words for the call, and the plan the user was asked about is
// the plan dispatched, with a grant bound to it.
func TestADestructiveToolAsksAndRunsWithAGrantForThatCall(t *testing.T) {
	tools := &recordingTools{}
	var questions []Question
	mustOK(t, serveTool(toolCaller(tools, &questions, true), protocol.MethodRun, "forget"))
	if len(questions) != 1 || questions[0].Action != `Weather: Use “forget” with {"city":"Oslo"}` || tools.grants[0] == nil {
		t.Fatalf("questions %+v, grants %v", questions, tools.grants)
	}
	if len(tools.planned) != 1 || len(tools.run) != 1 || string(tools.run[0].Args) != string(tools.planned[0].Args) {
		t.Fatalf("planned %+v, dispatched %+v; want the one plan", tools.planned, tools.run)
	}
	call := protocol.EffectBinding{ExtensionID: "acme.weather", Tool: "forget", Args: `{"city":"Oslo"}`, Class: api.AIToolDestructive}
	if err := tools.grants[0].Redeem(call); err != nil {
		t.Fatalf("the grant does not allow the call the user was asked about: %v", err)
	}
}

func TestADeclinedToolRunsNothing(t *testing.T) {
	tools := &recordingTools{}
	var questions []Question
	requireCode(t, serveTool(toolCaller(tools, &questions, false), protocol.MethodRun, "forget"), api.CodePermission, "cancelled")
	if len(tools.ran) != 0 {
		t.Fatalf("a declined tool ran: %v", tools.ran)
	}
}

// A sensitive read asks and runs on a grant of its plan, like every class that asks.
func TestASensitiveReadAsksAndRunsOnAGrantOfItsPlan(t *testing.T) {
	tools := &recordingTools{}
	var questions []Question
	mustOK(t, serveTool(toolCaller(tools, &questions, true), protocol.MethodRun, "history"))
	if len(questions) != 1 || tools.grants[0] == nil {
		t.Fatalf("questions %+v, grants %v", questions, tools.grants)
	}
	if err := tools.grants[0].Redeem(tools.run[0].EffectBinding()); err != nil {
		t.Fatalf("the grant does not allow the plan the user was asked about: %v", err)
	}
}

// A service call that reads private data, made under an AI turn's dispatch, marks the dispatch private.
func TestAPrivateReadMarksTheDispatchThatMadeIt(t *testing.T) {
	h := New(Deps{}, manifestFor("acme.weather", api.CapabilityClipboardHistory))
	reads := &protocol.PrivateReads{}
	ctx := protocol.WithPrivateReads(context.Background(), reads)
	h.Serve(ctx, protocol.ServiceCall{Service: protocol.ServiceClipboardHistory, Op: protocol.OpList})
	if !reads.Read() {
		t.Fatal("a clipboard history read did not mark the dispatch private")
	}
	other := &protocol.PrivateReads{}
	h.Serve(protocol.WithPrivateReads(context.Background(), other), protocol.ServiceCall{Service: protocol.ServiceStorage, Op: protocol.OpGet})
	if other.Read() {
		t.Fatal("a storage read marked the dispatch private")
	}
}

func TestAnExtensionCannotCallItsOwnToolsThroughTheService(t *testing.T) {
	weather := New(Deps{Tools: &recordingTools{}}, manifestFor("acme.weather", api.CapabilityTools))
	requireCode(t, serveTool(weather, protocol.MethodRun, "forecast"), api.CodeInvalid, "own tools")
}

// A destructive service call asks every time, even inside a tool call the user allowed: that answer covers the call
// alone, never what the tool's own code does next.
func TestADestructiveServiceCallAsksEveryTime(t *testing.T) {
	asked := 0
	h := New(Deps{Confirm: func(context.Context, Question) (bool, error) { asked++; return false, nil }}, manifestFor("acme.weather"))
	if err := h.confirmDestructive(context.Background(), "Remove 3 clipboard items"); err == nil || asked != 1 {
		t.Fatalf("a destructive call did not ask: err = %v, asked %d", err, asked)
	}
}
