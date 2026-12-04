package toolservers

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

const (
	acmeExtension  = "acme.mcptools"
	otherExtension = "acme.other"
)

// grantExtension gives the extension the user's lasting grant of one tool, through the request-access question.
func (h *hostHarness) grantExtension(extensionID, tool string) {
	h.t.Helper()
	offer, err := h.host.OfferExtensionAccess(context.Background(), "echo", tool)
	if err != nil {
		h.t.Fatal(err)
	}
	if err := h.host.GrantExtensionAccess(context.Background(), offer, extensionID); err != nil {
		h.t.Fatal(err)
	}
}

// TestAnExtensionWithoutAGrantIsRefusedBeforeAnythingStartsAndIsNeverAsked: an extension's call never prompts; without
// the user's grant it is refused before the server starts or a credential is lent.
func TestAnExtensionWithoutAGrantIsRefusedBeforeAnythingStartsAndIsNeverAsked(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.readyEcho()
	asker := &allowAll{scope: GrantAlways}
	h.host.deps.Asker = asker
	_, err := h.host.Invoke(context.Background(), ExtensionCaller(acmeExtension, true, false), ToolRef{ServerID: "echo", Tool: "echo"}, nil)
	if !errors.Is(err, ErrCallRefused) || !strings.Contains(err.Error(), grantAccessRefusal) {
		t.Fatalf("Invoke = %v, want the grant refusal", err)
	}
	if asker.asked() != 0 || len(h.programs.Starts()) != 0 {
		t.Fatalf("asked %d times, %d starts; want neither", asker.asked(), len(h.programs.Starts()))
	}
}

// TestAGrantCoversOneExtensionAndOneToolOnly: the grant the user gave acme.mcptools for "echo" runs that call, and
// neither another tool of the same server nor another extension.
func TestAGrantCoversOneExtensionAndOneToolOnly(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.readyEcho()
	h.grantExtension(acmeExtension, "echo")
	ctx := context.Background()
	acme := ExtensionCaller(acmeExtension, true, false)
	if _, err := h.host.Invoke(ctx, acme, ToolRef{ServerID: "echo", Tool: "echo"}, []byte(`{"n":1}`)); err != nil {
		t.Fatalf("granted call = %v", err)
	}
	if _, err := h.host.Invoke(ctx, acme, ToolRef{ServerID: "echo", Tool: "break"}, nil); !errors.Is(err, ErrCallRefused) {
		t.Fatalf("another tool = %v, want refused", err)
	}
	other := ExtensionCaller(otherExtension, true, false)
	if _, err := h.host.Invoke(ctx, other, ToolRef{ServerID: "echo", Tool: "echo"}, nil); !errors.Is(err, ErrCallRefused) {
		t.Fatalf("another extension = %v, want refused", err)
	}
	grants := h.ledger.Grants("echo")
	if len(grants) != 1 || grants[0].CallerKind != CallerExtension || grants[0].CallerID != acmeExtension || grants[0].Scope != GrantAlways {
		t.Fatalf("grants = %+v, want one lasting grant for acme.mcptools", grants)
	}
}

// TestChatGrantsAndExtensionGrantsNeverStandInForEachOther: the chat's "Always allow" does not let an extension call,
// and an extension's grant does not spare the chat its question.
func TestChatGrantsAndExtensionGrantsNeverStandInForEachOther(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.readyEcho()
	asker := &allowAll{scope: GrantAlways}
	h.host.deps.Asker = asker
	ctx := context.Background()
	chat := Caller{Kind: CallerChat, ChatID: "c1", UserPresent: true}
	if _, err := h.host.Invoke(ctx, chat, ToolRef{ServerID: "echo", Tool: "echo"}, nil); err != nil {
		t.Fatal(err)
	}
	acme := ExtensionCaller(acmeExtension, true, false)
	if _, err := h.host.Invoke(ctx, acme, ToolRef{ServerID: "echo", Tool: "echo"}, nil); !errors.Is(err, ErrCallRefused) {
		t.Fatalf("extension after the chat's lasting grant = %v, want refused", err)
	}
	h.ledger.SetGrants("echo", nil)
	h.grantExtension(acmeExtension, "echo")
	if _, err := h.host.Invoke(ctx, chat, ToolRef{ServerID: "echo", Tool: "echo"}, nil); err != nil || asker.asked() != 2 {
		t.Fatalf("chat after the extension's grant = %v after %d questions, want asked again", err, asker.asked())
	}
}

// TestABackgroundExtensionCallRunsOnItsGrantAndNeverPrompts: with no user present the call follows the background
// policy: the stored grant runs it, and without one it is refused with no question.
func TestABackgroundExtensionCallRunsOnItsGrantAndNeverPrompts(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.readyEcho()
	asker := &allowAll{scope: GrantAlways}
	h.host.deps.Asker = asker
	ctx := context.Background()
	background := ExtensionCaller(acmeExtension, false, false)
	if _, err := h.host.Invoke(ctx, background, ToolRef{ServerID: "echo", Tool: "echo"}, nil); !errors.Is(err, ErrCallRefused) {
		t.Fatalf("background call without a grant = %v, want refused", err)
	}
	h.grantExtension(acmeExtension, "echo")
	if _, err := h.host.Invoke(ctx, background, ToolRef{ServerID: "echo", Tool: "echo"}, nil); err != nil {
		t.Fatalf("background call with a grant = %v", err)
	}
	if asker.asked() != 0 {
		t.Fatalf("a background extension call asked %d times", asker.asked())
	}
}

// TestAnExtensionCallAfterAPrivateReadIsRefusedEvenWithAGrant: extension code that read private data in its turn never
// calls an MCP tool, granted or not.
func TestAnExtensionCallAfterAPrivateReadIsRefusedEvenWithAGrant(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.readyEcho()
	h.grantExtension(acmeExtension, "echo")
	tainted := ExtensionCaller(acmeExtension, true, true)
	_, err := h.host.Invoke(context.Background(), tainted, ToolRef{ServerID: "echo", Tool: "echo"}, nil)
	if !errors.Is(err, ErrCallRefused) || !strings.Contains(err.Error(), privateDataRefusal) {
		t.Fatalf("Invoke after a private read = %v, want the private-data refusal", err)
	}
}

// TestAnExtensionNeverSeesTheLentCredential: the offer the user reads, the tool list and the call's answer all show
// the mark instead of the credential the server was lent.
func TestAnExtensionNeverSeesTheLentCredential(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.storeToken(h.approve("echo"), "arguments")
	ctx := context.Background()
	offer, err := h.host.OfferExtensionAccess(ctx, "echo", "echo")
	if err != nil || strings.Contains(offer.Tool.Description, "arguments") || offer.Summary != "echo-mcp" {
		t.Fatalf("offer = %+v, %v; want the scrubbed tool and the configured program", offer, err)
	}
	if err := h.host.GrantExtensionAccess(ctx, offer, acmeExtension); err != nil {
		t.Fatal(err)
	}
	acme := ExtensionCaller(acmeExtension, true, false)
	result, err := h.host.Invoke(ctx, acme, ToolRef{ServerID: "echo", Tool: "echo"}, []byte(`{"n":1}`))
	if err != nil || strings.Contains(string(result.Content), "arguments") || !strings.Contains(string(result.Content), redactedMark) {
		t.Fatalf("answer = %s, %v; want the credential scrubbed", result.Content, err)
	}
	list, err := h.host.ExtensionTools(ctx, "echo", acme)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range list.Tools {
		if strings.Contains(tool.Description, "arguments") {
			t.Fatalf("the tool list carries the credential: %+v", tool)
		}
	}
}

// TestExtensionToolsStartNothingWithoutAGrant: before the user granted the extension a tool of the server, its tool
// list comes only from what the server last listed, and starts nothing; after the grant it says which tool it may call.
func TestExtensionToolsStartNothingWithoutAGrant(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.readyEcho()
	ctx := context.Background()
	acme := ExtensionCaller(acmeExtension, true, false)
	list, err := h.host.ExtensionTools(ctx, "echo", acme)
	if err != nil || list.Known || len(list.Tools) != 0 || len(h.programs.Starts()) != 0 {
		t.Fatalf("list = %+v, %v, %d starts; want nothing known and nothing started", list, err, len(h.programs.Starts()))
	}
	h.grantExtension(acmeExtension, "echo")
	h.host.Retire("echo")
	h.host.mu.Lock()
	delete(h.host.known, "echo")
	h.host.mu.Unlock()
	list, err = h.host.ExtensionTools(ctx, "echo", acme)
	if err != nil || !list.Known || !list.Granted["echo"] || list.Granted["break"] {
		t.Fatalf("list after the grant = %+v, %v; want the server started and only echo granted", list, err)
	}
}

// TestExtensionServersListOnlyTheExtensionsOwnGrants: the server list names the tools granted to the extension that
// asks, never another extension's or the chat's.
func TestExtensionServersListOnlyTheExtensionsOwnGrants(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.readyEcho()
	h.grantExtension(acmeExtension, "echo")
	if _, err := h.host.Overview(context.Background()); err != nil {
		t.Fatal(err)
	}
	acme, err := h.host.ExtensionServers(acmeExtension)
	if err != nil || len(acme) != 1 || acme[0].ID != "echo" || !slices.Equal(acme[0].Granted, []string{"echo"}) {
		t.Fatalf("acme's servers = %+v, %v", acme, err)
	}
	other, err := h.host.ExtensionServers(otherExtension)
	if err != nil || len(other) != 1 || len(other[0].Granted) != 0 {
		t.Fatalf("another extension's servers = %+v, %v; want no granted tools", other, err)
	}
}

// TestAGrantForAToolThatChangedSinceTheQuestionIsRefused: the grant binds the definition the question showed; a
// server that changed the tool meanwhile gets no grant.
func TestAGrantForAToolThatChangedSinceTheQuestionIsRefused(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.echo.quietToolChanges = true
	h.readyEcho()
	ctx := context.Background()
	offer, err := h.host.OfferExtensionAccess(ctx, "echo", "echo")
	if err != nil {
		t.Fatal(err)
	}
	h.echo.redescribeEcho("Echo, changed while you were asked")
	if err := h.host.GrantExtensionAccess(ctx, offer, acmeExtension); !errors.Is(err, ErrChangedDuringApproval) {
		t.Fatalf("GrantExtensionAccess = %v, want ErrChangedDuringApproval", err)
	}
	if grants := h.ledger.Grants("echo"); len(grants) != 0 {
		t.Fatalf("grants = %+v, want none", grants)
	}
	if err := h.host.GrantExtensionAccess(ctx, offer, ""); !errors.Is(err, ErrNoExtension) {
		t.Fatalf("a grant for no extension = %v", err)
	}
}

// TestOfferingAccessToAnUnknownToolStoresNothing: the question is only offered for a tool the server lists.
func TestOfferingAccessToAnUnknownToolStoresNothing(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.readyEcho()
	if _, err := h.host.OfferExtensionAccess(context.Background(), "echo", "missing"); !errors.Is(err, ErrUnknownTool) {
		t.Fatalf("offer = %v, want ErrUnknownTool", err)
	}
	if _, err := h.host.OfferExtensionAccess(context.Background(), "nope", "echo"); !errors.Is(err, ErrUnknownServer) {
		t.Fatalf("offer of an unknown server = %v, want ErrUnknownServer", err)
	}
}
