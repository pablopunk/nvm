package services

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// recordingTools is a tool host with one tool of each kind that matters here, which records the calls it runs.
type recordingTools struct {
	ran    []string
	grants []*protocol.EffectGrant
}

var toolClasses = map[string]api.AIToolClass{"forecast": api.AIToolRead, "history": api.AIToolSensitiveRead, "forget": api.AIToolDestructive}

func (r *recordingTools) List(string) []api.AIToolRecord {
	return []api.AIToolRecord{{ExtensionID: "acme.weather", Name: "forecast", Class: api.AIToolRead}}
}

func (r *recordingTools) Plan(extensionID, tool string, args json.RawMessage) (protocol.ToolPlan, error) {
	record := api.AIToolRecord{ExtensionID: extensionID, ExtensionTitle: "Weather", Name: tool, Class: toolClasses[tool]}
	return protocol.ToolPlan{Tool: record, Args: json.RawMessage(`{"city":"Oslo"}`)}, nil
}

func (r *recordingTools) Call(_ context.Context, _, tool string, _ json.RawMessage, grant *protocol.EffectGrant) (json.RawMessage, error) {
	r.ran = append(r.ran, tool)
	r.grants = append(r.grants, grant)
	return json.RawMessage(`{"ok":true}`), nil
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

// A destructive tool asks the palette with the host's own words for the call, and runs with a grant bound to that call.
func TestADestructiveToolAsksAndRunsWithAGrantForThatCall(t *testing.T) {
	tools := &recordingTools{}
	var questions []Question
	mustOK(t, serveTool(toolCaller(tools, &questions, true), protocol.MethodRun, "forget"))
	if len(questions) != 1 || questions[0].Action != `Weather: Use “forget” with city "Oslo"` || tools.grants[0] == nil {
		t.Fatalf("questions %+v, grants %v", questions, tools.grants)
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

// A sensitive read asks, but the answer approves only reading: the tool's own service calls still ask before removing.
func TestASensitiveReadAsksButIsNotApprovedToRemove(t *testing.T) {
	tools := &recordingTools{}
	var questions []Question
	mustOK(t, serveTool(toolCaller(tools, &questions, true), protocol.MethodRun, "history"))
	if len(questions) != 1 || tools.grants[0] != nil {
		t.Fatalf("questions %+v, grants %v", questions, tools.grants)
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
