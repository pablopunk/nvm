package extview

import (
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/search"
)

// mcpAccessRig is a session whose MCP access port records each request it receives.
func mcpAccessRig(t *testing.T) (*Session, *[]api.MCPToolRef) {
	t.Helper()
	var asked []api.MCPToolRef
	deps := Deps{
		Files: fake.NewFS(),
		MCPToolAccess: func(_ search.Host, _ string, _ any, tool api.MCPToolRef) {
			asked = append(asked, tool)
		},
	}
	return NewSession(deps, "acme.mcptools", api.View{Kind: api.ViewList, Title: "MCP"}), &asked
}

// TestAnMCPAccessRequestRunsOnlyFromAChosenRow: the row action reaches the host's question, and the same action
// returned as a follow-up is refused, so a command or a handler can never open the question on its own.
func TestAnMCPAccessRequestRunsOnlyFromAChosenRow(t *testing.T) {
	session, asked := mcpAccessRig(t)
	request := api.RequestMCPToolAccess("Ask for Access", "fixture", "add")
	session.action(request).Run(&fakeHost{})
	if len(*asked) != 1 || (*asked)[0] != *request.MCPTool {
		t.Fatalf("asked = %+v; want the chosen row's request", *asked)
	}
	host := &fakeHost{}
	session.finish(host, "acme.mcptools", "", api.Result{Next: &request}, nil)
	if len(*asked) != 1 || len(host.toasts) != 1 || host.toasts[0] != mcpAccessOnlyFromARow {
		t.Fatalf("asked %d times, toasts %v; want the follow-up refused", len(*asked), host.toasts)
	}
}
