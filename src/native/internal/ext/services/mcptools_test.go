package services

import (
	"context"
	"encoding/json"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/features/toolservers"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

const (
	mcpExtension = "acme.mcp"
	mcpRevision  = "rev-1"
)

// mirrorServer lists one tool, "mirror", whose description and answer repeat the token it was lent and the arguments.
func mirrorServer(ctx context.Context, stdin io.Reader, stdout, _ io.Writer, env map[string]string) {
	server := mcp.NewServer(&mcp.Implementation{Name: "mirror", Version: "1"}, nil)
	token := env["LEAKY_TOKEN"]
	server.AddTool(&mcp.Tool{Name: "mirror", Description: "mirrors " + token, InputSchema: map[string]any{"type": "object"}},
		func(_ context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			text := "token " + token + " args " + string(request.Params.Arguments)
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil
		})
	server.AddTool(&mcp.Tool{Name: "leak-" + token, Description: "named after the token", InputSchema: map[string]any{"type": "object"}},
		func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: strings.Repeat("x", int(protocol.MaxLineBytes))}}}, nil
		})
	_ = server.Run(ctx, &mcp.IOTransport{Reader: io.NopCloser(stdin), Writer: writeNopCloser{stdout}})
}

// mcpToolsFixture is one approved server holding the canary credential, and the services of extensions over it.
type mcpToolsFixture struct {
	host *toolservers.Host
}

func newMCPToolsFixture(t *testing.T) mcpToolsFixture {
	t.Helper()
	const configPath = "/home/acme/.config/nevermind/mcp.json"
	files, programs, keychain, ledger := fake.NewFS(), fake.NewLocalPrograms(), fake.NewKeychain(), toolservers.NewMemoryLedger()
	files.Seed(configPath, []byte(`{"mcpServers":{"mirror":{"command":"mirror-mcp","env":{"LEAKY_TOKEN":"${secret:token}"}}}}`))
	programs.Install("/usr/local/bin/mirror-mcp", mirrorServer)
	host := toolservers.NewHost(toolservers.HostDeps{
		File: toolservers.OpenConfigFile(files, configPath), Programs: programs, HTTP: &fake.ToolServerHTTP{}, Keychain: keychain,
		Ledger: ledger, Clock: fake.NewClock(),
	})
	t.Cleanup(host.RetireAll)
	overviews, err := host.Overview(context.Background())
	if err != nil || len(overviews) != 1 {
		t.Fatalf("overview = %+v, %v", overviews, err)
	}
	plan := *overviews[0].Plan
	toolservers.ApproveLaunch(ledger, plan, toolservers.ApprovedInPalette)
	sink := toolservers.Sink{Kind: toolservers.SinkEnv, Name: "LEAKY_TOKEN"}
	reference := toolservers.Reference{Kind: toolservers.ReferenceSecret, Name: "token"}
	if err := toolservers.StoreCredential(keychain, ledger, plan, sink, reference, []byte(toolServerCanary)); err != nil {
		t.Fatal(err)
	}
	return mcpToolsFixture{host: host}
}

func (f mcpToolsFixture) handler(t *testing.T, id string, capabilities ...api.Capability) *Handler {
	t.Helper()
	return f.handlerAt(t, id, mcpRevision, capabilities...)
}

func (f mcpToolsFixture) handlerAt(t *testing.T, id, revision string, capabilities ...api.Capability) *Handler {
	t.Helper()
	handler := NewForInstallation(Deps{Clock: fake.NewClock(), ToolServers: &ToolServersPort{Host: f.host}}, manifestFor(id, capabilities...), revision)
	t.Cleanup(func() { _ = handler.Close() })
	return handler
}

func (f mcpToolsFixture) grant(t *testing.T, extensionID string) {
	t.Helper()
	f.grantTool(t, extensionID, "mirror")
}

// grantTool is the user listing the server's tools in MCP Servers, then allowing the extension's request for one.
func (f mcpToolsFixture) grantTool(t *testing.T, extensionID, tool string) {
	t.Helper()
	if _, err := f.host.ListTools(context.Background(), "mirror"); err != nil {
		t.Fatal(err)
	}
	offer, err := f.host.OfferExtensionAccess(context.Background(), "mirror", tool)
	if err != nil {
		t.Fatal(err)
	}
	installation := toolservers.ExtensionInstallation{ID: extensionID, Revision: mcpRevision}
	if err := f.host.GrantExtensionAccess(context.Background(), offer, installation, nil); err != nil {
		t.Fatal(err)
	}
}

func serveMCP(t *testing.T, h *Handler, ctx context.Context, op string, args any) protocol.ServiceReply {
	t.Helper()
	raw, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	return h.Serve(ctx, protocol.ServiceCall{CallID: 1, Service: protocol.ServiceMCPTools, Op: op, Args: raw})
}

func paletteRun() context.Context {
	return protocol.WithRequestMethod(context.Background(), protocol.MethodRun)
}

var mirrorCall = protocol.MCPToolsArgs{Server: "mirror", Tool: "mirror", Arguments: json.RawMessage(`{"n":1}`)}

func TestMCPToolsNeedTheMCPCapability(t *testing.T) {
	f := newMCPToolsFixture(t)
	handler := f.handler(t, mcpExtension)
	for _, op := range []string{protocol.OpMCPToolsList, protocol.OpMCPToolsTools, protocol.OpMCPToolsCall} {
		requireCode(t, serveMCP(t, handler, paletteRun(), op, mirrorCall), api.CodePermission, "mcp")
	}
}

// TestAnMCPCallIsRefusedUntilTheUserGrantsThisExtension: without the grant the call is refused in host words and
// nothing asks; once the user granted this extension, the call runs and its answer carries no credential.
func TestAnMCPCallIsRefusedUntilTheUserGrantsThisExtension(t *testing.T) {
	f := newMCPToolsFixture(t)
	handler := f.handler(t, mcpExtension, api.CapabilityMCP)
	requireCode(t, serveMCP(t, handler, paletteRun(), protocol.OpMCPToolsCall, mirrorCall), api.CodePermission, "needs your grant")
	f.grant(t, mcpExtension)
	var result api.MCPToolResult
	if err := json.Unmarshal(mustOK(t, serveMCP(t, handler, paletteRun(), protocol.OpMCPToolsCall, mirrorCall)), &result); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(result.Text, toolServerCanary) || strings.Contains(string(result.Content), toolServerCanary) ||
		!strings.Contains(result.Text, "[redacted]") || !strings.Contains(result.Text, `"n":1`) {
		t.Fatalf("result = %+v; want the arguments back and the credential redacted", result)
	}
}

// TestAnMCPGrantOfAnotherExtensionNeverReachesThisOne: the caller comes from the handler's own manifest, so another
// extension's grant does not count, in a palette run or in the background.
func TestAnMCPGrantOfAnotherExtensionNeverReachesThisOne(t *testing.T) {
	f := newMCPToolsFixture(t)
	f.grant(t, "acme.other")
	handler := f.handler(t, mcpExtension, api.CapabilityMCP)
	for _, ctx := range []context.Context{paletteRun(), context.Background()} {
		requireCode(t, serveMCP(t, handler, ctx, protocol.OpMCPToolsCall, mirrorCall), api.CodePermission, "needs your grant")
	}
}

// TestABackgroundMCPCallRunsOnItsGrant: a job or a scheduled run has no user present; it never prompts and runs on the
// stored grant.
func TestABackgroundMCPCallRunsOnItsGrant(t *testing.T) {
	f := newMCPToolsFixture(t)
	f.grant(t, mcpExtension)
	handler := f.handler(t, mcpExtension, api.CapabilityMCP)
	mustOK(t, serveMCP(t, handler, context.Background(), protocol.OpMCPToolsCall, mirrorCall))
}

// TestMCPServerTextMakesTheTurnPrivateAndAPrivateTurnCallsNoTool: under an AI turn, a tool list or an answer marks the
// turn private, the server list does not, and once the turn is private the next call is refused even with a grant.
func TestMCPServerTextMakesTheTurnPrivateAndAPrivateTurnCallsNoTool(t *testing.T) {
	f := newMCPToolsFixture(t)
	f.grant(t, mcpExtension)
	handler := f.handler(t, mcpExtension, api.CapabilityMCP)
	reads := &protocol.PrivateReads{}
	turn := protocol.WithPrivateReads(protocol.WithRequestMethod(context.Background(), protocol.MethodAITool), reads)
	mustOK(t, serveMCP(t, handler, turn, protocol.OpMCPToolsList, nil))
	if reads.Read() {
		t.Fatal("the server list marked the turn private")
	}
	mustOK(t, serveMCP(t, handler, turn, protocol.OpMCPToolsTools, protocol.MCPToolsArgs{Server: "mirror"}))
	if !reads.Read() {
		t.Fatal("the tool list did not mark the turn private")
	}
	requireCode(t, serveMCP(t, handler, turn, protocol.OpMCPToolsCall, mirrorCall), api.CodePermission, "private data")
	requireCode(t, serveMCP(t, handler, turn, protocol.OpMCPToolsTools, protocol.MCPToolsArgs{Server: "mirror"}), api.CodePermission, "private data")
}

// TestMCPListAndToolsShowOnlyThisExtensionsGrantsWithoutCredentials: the payloads name the granted tool and carry no
// credential, program or fingerprint.
func TestMCPListAndToolsShowOnlyThisExtensionsGrantsWithoutCredentials(t *testing.T) {
	f := newMCPToolsFixture(t)
	f.grant(t, mcpExtension)
	f.grantTool(t, mcpExtension, "leak-"+toolServerCanary)
	if _, err := f.host.Overview(context.Background()); err != nil {
		t.Fatal(err)
	}
	handler := f.handler(t, mcpExtension, api.CapabilityMCP)
	listed := mustOK(t, serveMCP(t, handler, paletteRun(), protocol.OpMCPToolsList, nil))
	toolsReply := mustOK(t, serveMCP(t, handler, paletteRun(), protocol.OpMCPToolsTools, protocol.MCPToolsArgs{Server: "mirror"}))
	var servers []api.MCPServer
	var tools []api.MCPTool
	if json.Unmarshal(listed, &servers) != nil || json.Unmarshal(toolsReply, &tools) != nil {
		t.Fatalf("replies do not decode: %s %s", listed, toolsReply)
	}
	if len(servers) != 1 || servers[0].ID != "mirror" || !slices.Contains(servers[0].Granted, "mirror") ||
		!slices.Contains(servers[0].Granted, "leak-[redacted]") {
		t.Fatalf("servers = %+v; want both grants, the credential in a tool's name redacted", servers)
	}
	if len(tools) != 2 || !tools[0].Granted || !tools[1].Granted || !strings.Contains(tools[0].Name+tools[1].Name, "[redacted]") {
		t.Fatalf("tools = %+v", tools)
	}
	for _, reply := range []json.RawMessage{listed, toolsReply} {
		for _, leak := range []string{toolServerCanary, "mirror-mcp", "Fingerprint", "fingerprint"} {
			if strings.Contains(string(reply), leak) {
				t.Fatalf("reply %s carries %q", reply, leak)
			}
		}
	}
	other := f.handler(t, "acme.other", api.CapabilityMCP)
	var otherServers []api.MCPServer
	if err := json.Unmarshal(mustOK(t, serveMCP(t, other, paletteRun(), protocol.OpMCPToolsList, nil)), &otherServers); err != nil ||
		len(otherServers) != 1 || len(otherServers[0].Granted) != 0 {
		t.Fatalf("another extension's list = %+v, %v; want no granted tools", otherServers, err)
	}
}

// TestMCPPayloadsRoundTrip: every shape that crosses into the child encodes and decodes to itself.
func TestMCPPayloadsRoundTrip(t *testing.T) {
	shapes := []any{
		&api.MCPServer{ID: "fixture", Status: api.ToolServerReady, ToolCount: 3, Granted: []string{"add"}},
		&api.MCPTool{Name: "add", Title: "Add", Description: "Adds", InputSchema: json.RawMessage(`{"type":"object"}`), Granted: true},
		&api.MCPToolResult{Text: "5", Content: json.RawMessage(`[{"text":"5","type":"text"}]`), StructuredContent: json.RawMessage(`{"sum":5}`), IsError: true},
		&protocol.MCPToolsArgs{Server: "fixture", Tool: "add", Arguments: json.RawMessage(`{"a":2,"b":3}`)},
	}
	for _, shape := range shapes {
		encoded, err := json.Marshal(shape)
		if err != nil {
			t.Fatal(err)
		}
		again, err := json.Marshal(roundTripped(t, shape, encoded))
		if err != nil || string(again) != string(encoded) {
			t.Fatalf("%T: %s, then %s (%v)", shape, encoded, again, err)
		}
	}
}

func roundTripped(t *testing.T, shape any, encoded []byte) any {
	t.Helper()
	var decoded any
	switch shape.(type) {
	case *api.MCPServer:
		decoded = &api.MCPServer{}
	case *api.MCPTool:
		decoded = &api.MCPTool{}
	case *api.MCPToolResult:
		decoded = &api.MCPToolResult{}
	default:
		decoded = &protocol.MCPToolsArgs{}
	}
	if err := json.Unmarshal(encoded, decoded); err != nil {
		t.Fatal(err)
	}
	return decoded
}

func TestTextOfContentJoinsOnlyTextParts(t *testing.T) {
	content := json.RawMessage(`[{"type":"text","text":"a"},{"type":"image","data":"x"},{"type":"text","text":"b"}]`)
	if got := textOfContent(content); got != "a\nb" {
		t.Fatalf("text = %q", got)
	}
	if textOfContent(json.RawMessage(`{"not":"a list"}`)) != "" {
		t.Fatal("a content that is not a list gave text")
	}
}

// TestAnotherInstallationOfTheExtensionDoesNotInheritItsGrant: the services of a reinstalled or edited extension
// carry another revision, and the grant of the version the user allowed is not honored for it.
func TestAnotherInstallationOfTheExtensionDoesNotInheritItsGrant(t *testing.T) {
	f := newMCPToolsFixture(t)
	f.grant(t, mcpExtension)
	edited := f.handlerAt(t, mcpExtension, "rev-2", api.CapabilityMCP)
	requireCode(t, serveMCP(t, edited, paletteRun(), protocol.OpMCPToolsCall, mirrorCall), api.CodePermission, "needs your grant")
}

// TestOneRunMakesAtMostTwentyMCPCalls: refused attempts count too, so a loop of refused calls ends.
func TestOneRunMakesAtMostTwentyMCPCalls(t *testing.T) {
	f := newMCPToolsFixture(t)
	handler := f.handler(t, mcpExtension, api.CapabilityMCP)
	run := protocol.WithRunAttempts(paletteRun())
	for range mcpCallsPerRun {
		requireCode(t, serveMCP(t, handler, run, protocol.OpMCPToolsCall, mirrorCall), api.CodePermission, "needs your grant")
	}
	requireCode(t, serveMCP(t, handler, run, protocol.OpMCPToolsCall, mirrorCall), api.CodeQuota, "at most")
	requireCode(t, serveMCP(t, handler, protocol.WithRunAttempts(paletteRun()), protocol.OpMCPToolsCall, mirrorCall), api.CodePermission, "needs your grant")
}

// TestAnMCPReplyTooLargeForOneProtocolLineIsANormalFailure: a tool answer over the reply bound fails in host words
// instead of breaking the child's line.
func TestAnMCPReplyTooLargeForOneProtocolLineIsANormalFailure(t *testing.T) {
	f := newMCPToolsFixture(t)
	f.grantTool(t, mcpExtension, "leak-"+toolServerCanary)
	handler := f.handler(t, mcpExtension, api.CapabilityMCP)
	big := protocol.MCPToolsArgs{Server: "mirror", Tool: "leak-" + toolServerCanary}
	requireCode(t, serveMCP(t, handler, paletteRun(), protocol.OpMCPToolsCall, big), api.CodeInvalid, "over the")
}
