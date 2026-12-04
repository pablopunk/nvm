package tools

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/features/toolservers"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// TestListMCPServersReportsASignInOnlyTheUserCanStart: a remote server that needs a sign-in is listed as such, with the
// user as the one who signs in; the management tools offer no way to start it.
func TestListMCPServersReportsASignInOnlyTheUserCanStart(t *testing.T) {
	plan := toolservers.LaunchPlan{ServerID: "notion", Transport: toolservers.TransportHTTP, Target: &platform.ToolServerTarget{URL: "https://mcp.notion.com/mcp"}}
	host := &fakeToolServerManager{overviews: []toolservers.ServerOverview{{
		ID: "notion", Transport: toolservers.TransportHTTP, Status: toolservers.StatusNeedsSignIn, Plan: &plan, SignIn: toolservers.SignInNeeded,
	}}}
	result, err := manageTool(t, host, "list_mcp_servers").Run(userTurn(), json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Needs sign-in", "the user signs in from MCP Servers", "you cannot start it"} {
		if !strings.Contains(result.Text, want) {
			t.Fatalf("list %q lacks %q", result.Text, want)
		}
	}
	if refusal := mcpServerRefusal(host.overviews[0]); !strings.Contains(refusal, "only the user can start it") {
		t.Fatalf("refusal = %q", refusal)
	}
}
