package child

import (
	"encoding/json"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

func TestMCPToolsFixtureRowsRunAGrantedToolAndAskForTheOthers(t *testing.T) {
	result := runFixtureCommand(t, "acme.mcptools", "states")
	if result.View == nil || len(result.View.Items) != 4 || result.View.Validate() != nil {
		t.Fatalf("view = %+v; want four valid rows", result.View)
	}
	granted, asks, unavailable, failed := result.View.Items[0], result.View.Items[1], result.View.Items[2], result.View.Items[3]
	if granted.Primary == nil || granted.Primary.Kind != api.ActionRun || granted.Primary.Ref.Args["tool"] != "add" {
		t.Fatalf("granted row primary = %+v; want the run of add", granted.Primary)
	}
	access := asks.Primary
	if access == nil || access.Kind != api.ActionMCPToolAccess || access.MCPTool == nil || *access.MCPTool != (api.MCPToolRef{Server: "fixture", Tool: "echo"}) {
		t.Fatalf("not granted row primary = %+v; want the request for echo", access)
	}
	if access.Ref != nil || access.Text != "" {
		t.Fatalf("the request carries a handler or a value: %+v", access)
	}
	if !unavailable.Disabled || unavailable.Primary != nil || !failed.Disabled {
		t.Fatalf("unavailable %+v, failed %+v; want both informational", unavailable, failed)
	}
}

func TestMCPToolsFixtureListLoadsAfterPaintAndHasAnEmptyState(t *testing.T) {
	for _, command := range []string{"tools", "empty"} {
		result := runFixtureCommand(t, "acme.mcptools", command)
		if result.View == nil || result.View.EmptyView == nil || len(result.View.Items) != 0 {
			t.Fatalf("%s view = %+v; want an empty list with its empty state", command, result.View)
		}
	}
	if result := runFixtureCommand(t, "acme.mcptools", "tools"); result.View.Source == nil || result.View.Source.Loader != "tools" {
		t.Fatalf("tools view = %+v; want it filled by the tools loader", result.View)
	}
}

func TestMCPToolsFixtureAsksForAccessFromARowTheUserChooses(t *testing.T) {
	result := runFixtureCommand(t, "acme.mcptools", "allow-add")
	if result.Next != nil || result.View == nil || len(result.View.Items) != 1 {
		t.Fatalf("result = %+v; want one row and no follow-up", result)
	}
	ask := result.View.Items[0].Primary
	if ask == nil || ask.Kind != api.ActionMCPToolAccess || ask.Validate() != nil || *ask.MCPTool != (api.MCPToolRef{Server: "fixture", Tool: "add"}) {
		t.Fatalf("row primary = %+v; want the request for add", ask)
	}
}

func TestMCPToolAccessActionRoundTripsAndNeedsAServerAndATool(t *testing.T) {
	action := api.RequestMCPToolAccess("Ask for Access", "fixture", "add")
	encoded, err := json.Marshal(action)
	if err != nil {
		t.Fatal(err)
	}
	var decoded api.Action
	if err := json.Unmarshal(encoded, &decoded); err != nil || decoded.Validate() != nil || *decoded.MCPTool != *action.MCPTool {
		t.Fatalf("decoded = %+v (%v) from %s", decoded, err, encoded)
	}
	for _, bad := range []api.Action{api.RequestMCPToolAccess("Ask", "", "add"), api.RequestMCPToolAccess("Ask", "fixture", ""), {Kind: api.ActionMCPToolAccess}} {
		if bad.Validate() == nil {
			t.Errorf("%+v validated", bad)
		}
	}
}

func TestRemoteMCPCallSendsAnObjectAndDecodesTheAnswer(t *testing.T) {
	link, sent := shellLink(t, protocol.ServiceReply{Data: json.RawMessage(`{"text":"5","content":[{"type":"text","text":"5"}]}`)})
	result, err := remoteMCPTools{link: link}.Call("fixture", "add", nil)
	if err != nil || result.Text != "5" {
		t.Fatalf("Call = %+v, %v", result, err)
	}
	var args protocol.MCPToolsArgs
	if err := json.Unmarshal(sent.Args, &args); err != nil {
		t.Fatal(err)
	}
	if sent.Service != protocol.ServiceMCPTools || sent.Op != protocol.OpMCPToolsCall || args.Server != "fixture" ||
		args.Tool != "add" || string(args.Arguments) != `{}` {
		t.Fatalf("sent %s.%s %+v; want mcpTools.call of add with an empty object", sent.Service, sent.Op, args)
	}
}
