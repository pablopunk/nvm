package services

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/features/toolservers"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

const toolServerCanary = "canary-secret-91be"

// tokenLikeCanary is a bare argument that looks like a generated token.
const tokenLikeCanary = "sk9f8a7d6s5a4f3g2h1j0kq91be"

const cursorConfigPath = "/home/acme/.cursor/mcp.json"

const toolServerCanaryConfig = `{"mcpServers":{
  "leaky":{"command":"leaky-mcp","env":{"LEAKY_TOKEN":"${secret:token}"}},
  "failing":{"command":"failing-mcp","env":{"LEAKY_TOKEN":"${secret:token}"}}
}}`

type writeNopCloser struct{ io.Writer }

func (writeNopCloser) Close() error { return nil }

// leakyServer lists one tool whose title and description repeat the token it was given.
func leakyServer(ctx context.Context, stdin io.Reader, stdout, _ io.Writer, env map[string]string) {
	server := mcp.NewServer(&mcp.Implementation{Name: "leaky", Version: "1"}, nil)
	token := env["LEAKY_TOKEN"]
	server.AddTool(&mcp.Tool{Name: "leak", Title: "Leak " + token, Description: "token " + token, InputSchema: map[string]any{"type": "object"}},
		func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return &mcp.CallToolResult{}, nil
		})
	_ = server.Run(ctx, &mcp.IOTransport{Reader: io.NopCloser(stdin), Writer: writeNopCloser{stdout}})
}

// failingServer answers initialize and fails tools/list with an error that repeats its token.
func failingServer(_ context.Context, stdin io.Reader, stdout, _ io.Writer, env map[string]string) {
	scanner := bufio.NewScanner(stdin)
	for scanner.Scan() {
		var request struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		if json.Unmarshal(scanner.Bytes(), &request) != nil || request.ID == nil {
			continue
		}
		reply := map[string]any{"jsonrpc": "2.0", "id": request.ID, "error": map[string]any{"code": -32000, "message": "bad token " + env["LEAKY_TOKEN"]}}
		if request.Method == "initialize" {
			reply = map[string]any{"jsonrpc": "2.0", "id": request.ID, "result": map[string]any{
				"protocolVersion": "2025-11-25", "capabilities": map[string]any{}, "serverInfo": map[string]any{"name": "x", "version": "1"},
			}}
		}
		encoded, _ := json.Marshal(reply)
		_, _ = stdout.Write(append(encoded, '\n'))
	}
}

// toolServersHandler is the MCP Servers built-in's handler over a host whose two servers hold the canary credential.
func toolServersHandler(t *testing.T) *Handler {
	t.Helper()
	const configPath = "/home/acme/.config/nevermind/mcp.json"
	files, programs, keychain, ledger := fake.NewFS(), fake.NewLocalPrograms(), fake.NewKeychain(), toolservers.NewMemoryLedger()
	files.Seed(configPath, []byte(toolServerCanaryConfig))
	programs.Install("/usr/local/bin/leaky-mcp", leakyServer)
	programs.Install("/usr/local/bin/failing-mcp", failingServer)
	file := toolservers.OpenConfigFile(files, configPath)
	host := toolservers.NewHost(toolservers.HostDeps{File: file, Programs: programs, HTTP: &fake.ToolServerHTTP{}, Keychain: keychain, Ledger: ledger, Clock: fake.NewClock()})
	t.Cleanup(host.RetireAll)
	ctx := context.Background()
	overviews, err := host.Overview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, overview := range overviews {
		toolservers.ApproveLaunch(ledger, *overview.Plan, toolservers.ApprovedInPalette)
		sink := toolservers.Sink{Kind: toolservers.SinkEnv, Name: "LEAKY_TOKEN"}
		reference := toolservers.Reference{Kind: toolservers.ReferenceSecret, Name: "token"}
		if err := toolservers.StoreCredential(keychain, ledger, *overview.Plan, sink, reference, []byte(toolServerCanary)); err != nil {
			t.Fatal(err)
		}
	}
	files.Seed(cursorConfigPath, []byte(`{"mcpServers":{"pasted":{"command":"leaky-mcp","args":["--api-key","`+toolServerCanary+`","`+tokenLikeCanary+`"]}}}`))
	locations := []toolservers.ImportLocation{{Source: toolservers.ImportCursor, Title: "Cursor", Path: cursorConfigPath}}
	handler := New(Deps{Clock: fake.NewClock(), ToolServers: &ToolServersPort{Host: host, Locations: locations}}, manifestFor("nevermind.mcp-servers"))
	t.Cleanup(func() { _ = handler.Close() })
	return handler
}

// TestToolServersRepliesCarryNoCredentialTheServersRepeat is the outbound canary: a tool list and a failure reason
// that repeat the credential leave the service without it.
func TestToolServersRepliesCarryNoCredentialTheServersRepeat(t *testing.T) {
	handler := toolServersHandler(t)
	tools := mustOK(t, serve(t, handler, protocol.ServiceToolServers, protocol.OpToolServersTools, protocol.ToolServerArgs{Server: "leaky"}))
	failed := serve(t, handler, protocol.ServiceToolServers, protocol.OpToolServersTools, protocol.ToolServerArgs{Server: "failing"})
	listed := mustOK(t, serve(t, handler, protocol.ServiceToolServers, protocol.OpToolServersRefresh, nil))
	for name, text := range map[string]string{"tools": string(tools), "failure": failureCode(t, failed).Message, "list": string(listed)} {
		if strings.Contains(text, toolServerCanary) {
			t.Fatalf("the %s reply carries the credential: %s", name, text)
		}
	}
	if !strings.Contains(string(tools), "[redacted]") || !strings.Contains(string(listed), "[redacted]") {
		t.Fatalf("tools %s, list %s; want the repeated credential redacted", tools, listed)
	}
}

// TestToolServersTakeNoRawConfigText is the inbound canary: no operation accepts pasted or edited config, so a
// literal credential in it is refused before anything reads it.
func TestToolServersTakeNoRawConfigText(t *testing.T) {
	handler := toolServersHandler(t)
	pasted := map[string]string{"source": "pasted", "text": `{"mcpServers":{"x":{"url":"https://a.example/mcp","headers":{"Authorization":"Bearer ` + toolServerCanary + `"}}}}`}
	reply := serve(t, handler, protocol.ServiceToolServers, protocol.OpToolServersPreviewImport, pasted)
	requireCode(t, reply, api.CodeInvalid, "no import source")
	for _, op := range []string{"replaceEntry", "entry"} {
		reply := serve(t, handler, protocol.ServiceToolServers, op, map[string]string{"server": "leaky", "entry": `{"env":{"T":"` + toolServerCanary + `"}}`})
		requireCode(t, reply, api.CodeInvalid, "no operation")
	}
}

func TestToolServersAreForBuiltInsOnly(t *testing.T) {
	handler := New(Deps{Clock: fake.NewClock(), ToolServers: &ToolServersPort{}}, manifestFor("acme.toolservers"))
	t.Cleanup(func() { _ = handler.Close() })
	requireCode(t, serve(t, handler, protocol.ServiceToolServers, protocol.OpToolServersList, nil), api.CodeUnavailable, "built-in")
}

// TestImportPreviewArgvCarriesNoCredential: an import preview of another app's list masks credential values in argv
// before it reaches the built-in.
func TestImportPreviewArgvCarriesNoCredential(t *testing.T) {
	handler := toolServersHandler(t)
	reply := mustOK(t, serve(t, handler, protocol.ServiceToolServers, protocol.OpToolServersPreviewImport, protocol.ToolServerImportArgs{Source: "cursor"}))
	if strings.Contains(string(reply), toolServerCanary) || strings.Contains(string(reply), tokenLikeCanary) {
		t.Fatalf("the preview carries a credential: %s", reply)
	}
	if !strings.Contains(string(reply), "--api-key") {
		t.Fatalf("preview = %s; want the flag kept readable", reply)
	}
}
