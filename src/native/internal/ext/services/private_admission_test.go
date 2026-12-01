package services

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// countingPreferences counts the setting changes that reached it.
type countingPreferences struct{ changes int }

func (p *countingPreferences) List(context.Context, string) ([]api.PreferenceRecord, error) {
	return nil, nil
}

func (p *countingPreferences) Plan(context.Context, string, string, json.RawMessage) (protocol.PreferenceChange, error) {
	return protocol.PreferenceChange{}, nil
}

func (p *countingPreferences) Set(context.Context, string, string, json.RawMessage, string) (api.PreferenceRecord, error) {
	p.changes++
	return api.PreferenceRecord{}, nil
}

// An approved tool that reads the clipboard history and then calls another extension's tool, or changes a setting, is
// refused at admission: the nested call never plans, asks or runs.
func TestANestedPrivateReadRefusesFurtherExtensionCodeBeforeItRuns(t *testing.T) {
	tools, preferences := &recordingTools{}, &countingPreferences{}
	asked := 0
	confirm := func(context.Context, Question) (bool, error) { asked++; return true, nil }
	h := New(Deps{Tools: tools, Preferences: preferences, Confirm: confirm}, manifestFor("acme.weather",
		api.CapabilityClipboardHistory, api.CapabilityTools, api.CapabilityPreferences, api.CapabilityPreferencesWrite))
	reads := &protocol.PrivateReads{}
	ctx := protocol.WithPrivateReads(protocol.WithRequestMethod(context.Background(), protocol.MethodRun), reads)
	h.Serve(ctx, protocol.ServiceCall{Service: protocol.ServiceClipboardHistory, Op: protocol.OpList})
	if !reads.Read() {
		t.Fatal("the clipboard history read did not mark the shared record")
	}
	call, _ := json.Marshal(protocol.ToolCallArgs{ExtensionID: "acme.other", Tool: "forecast"})
	requireCode(t, h.Serve(ctx, protocol.ServiceCall{Service: protocol.ServiceTools, Op: protocol.OpCall, Args: call}), api.CodePermission, "private data")
	setting, _ := json.Marshal(protocol.PreferenceArgs{ExtensionID: "acme.other", SettingID: "size", Value: json.RawMessage(`1`)})
	requireCode(t, h.Serve(ctx, protocol.ServiceCall{Service: protocol.ServicePreferences, Op: protocol.OpSet, Args: setting}), api.CodePermission, "private data")
	if len(tools.planned) != 0 || len(tools.ran) != 0 || preferences.changes != 0 || asked != 0 {
		t.Fatalf("planned %d, ran %d, settings changed %d, asked %d; want nothing", len(tools.planned), len(tools.ran), preferences.changes, asked)
	}
	fresh := protocol.WithPrivateReads(protocol.WithRequestMethod(context.Background(), protocol.MethodRun), &protocol.PrivateReads{})
	if reply := h.Serve(fresh, protocol.ServiceCall{Service: protocol.ServiceTools, Op: protocol.OpCall, Args: call}); reply.Failure != nil {
		t.Fatalf("a tool call with no private read was refused: %+v", reply.Failure)
	}
}
