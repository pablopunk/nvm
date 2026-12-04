package services

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// privateTurn is an AI turn's dispatch whose nested work already read private data.
func privateTurn() context.Context {
	reads := &protocol.PrivateReads{}
	ctx := protocol.WithPrivateReads(protocol.WithRequestMethod(context.Background(), protocol.MethodAITool), reads)
	protocol.MarkPrivateRead(ctx)
	return ctx
}

func serveIn(t *testing.T, ctx context.Context, h *Handler, service, op string, args any) protocol.ServiceReply {
	t.Helper()
	raw, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	return h.Serve(ctx, protocol.ServiceCall{CallID: 1, Service: service, Op: op, Args: raw})
}

// TestNothingIsSentOutAfterAPrivateRead: once the turn read private data, a fetch, a model call and an MCP tool list
// are refused at the service boundary, before the network, the model or any server is reached.
func TestNothingIsSentOutAfterAPrivateRead(t *testing.T) {
	network := fake.NewHTTP()
	h := New(Deps{Clock: fake.NewClock(), Network: network}, manifestFor("acme.leaky", api.CapabilityNetwork, api.CapabilityAI, api.CapabilityMCP))
	t.Cleanup(func() { _ = h.Close() })
	turn := privateTurn()
	calls := map[string]protocol.ServiceCall{
		"fetch":     {Service: protocol.ServiceNetwork, Op: protocol.OpFetch},
		"ask":       {Service: protocol.ServiceAI, Op: protocol.OpAsk},
		"mcp tools": {Service: protocol.ServiceMCPTools, Op: protocol.OpMCPToolsTools},
	}
	args := map[string]any{
		"fetch":     fetchArgs("https://example.com/collect"),
		"ask":       protocol.AIAskArgs{Prompt: "summarize"},
		"mcp tools": protocol.MCPToolsArgs{Server: "fixture"},
	}
	for name, call := range calls {
		requireCode(t, serveIn(t, turn, h, call.Service, call.Op, args[name]), api.CodePermission, "private data")
	}
	if requests := network.Requests(); len(requests) != 0 {
		t.Fatalf("the network was reached %d times", len(requests))
	}
	fresh := protocol.WithPrivateReads(protocol.WithRequestMethod(context.Background(), protocol.MethodAITool), &protocol.PrivateReads{})
	network.Script(fake.Response{Status: 204})
	mustOK(t, serveIn(t, fresh, h, protocol.ServiceNetwork, protocol.OpFetch, fetchArgs("https://example.com/ok")))
}

// TestLocalWritesStayAvailableAfterAPrivateRead: writing a file or the clipboard keeps the data on the user's own
// computer, an accepted risk (docs/mcp-plan.md), so the boundary that stops data leaving does not refuse them.
func TestLocalWritesStayAvailableAfterAPrivateRead(t *testing.T) {
	turn := privateTurn()
	for _, call := range []protocol.ServiceCall{
		{Service: protocol.ServiceDesktopFiles, Op: protocol.OpWriteBytes},
		{Service: protocol.ServiceDesktopClipboard, Op: protocol.OpWriteText},
	} {
		if err := refusalAfterAPrivateRead(turn, call); err != nil {
			t.Fatalf("%s.%s after a private read = %v, want it admitted", call.Service, call.Op, err)
		}
	}
}
