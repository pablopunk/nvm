package toolservers

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

var (
	acmeExtension  = ExtensionInstallation{ID: "acme.mcptools", Revision: "rev-1"}
	otherExtension = ExtensionInstallation{ID: "acme.other", Revision: "rev-1"}
)

// listEcho is the user opening the echo server's tools in MCP Servers: the server starts once and its list is known.
func (h *hostHarness) listEcho() {
	h.t.Helper()
	if _, err := h.host.ListTools(context.Background(), "echo"); err != nil {
		h.t.Fatal(err)
	}
}

// grantExtension gives the extension the user's lasting grant of one tool, through the request-access question.
func (h *hostHarness) grantExtension(installation ExtensionInstallation, tool string) {
	h.t.Helper()
	h.listEcho()
	offer, err := h.host.OfferExtensionAccess(context.Background(), "echo", tool)
	if err != nil {
		h.t.Fatal(err)
	}
	if err := h.host.GrantExtensionAccess(context.Background(), offer, installation, nil); err != nil {
		h.t.Fatal(err)
	}
}

func echoRef() ToolRef { return ToolRef{ServerID: "echo", Tool: "echo"} }

// TestAnExtensionWithoutAGrantIsRefusedBeforeAnythingStartsAndIsNeverAsked: an extension's call never prompts; without
// the user's grant it is refused before the server starts or a credential is lent.
func TestAnExtensionWithoutAGrantIsRefusedBeforeAnythingStartsAndIsNeverAsked(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.readyEcho()
	asker := &allowAll{scope: GrantAlways}
	h.host.deps.Asker = asker
	_, err := h.host.Invoke(context.Background(), ExtensionCaller(acmeExtension, true, false), echoRef(), nil)
	if !errors.Is(err, ErrCallRefused) || !strings.Contains(err.Error(), grantAccessRefusal) {
		t.Fatalf("Invoke = %v, want the grant refusal", err)
	}
	if asker.asked() != 0 || len(h.programs.Starts()) != 0 {
		t.Fatalf("asked %d times, %d starts; want neither", asker.asked(), len(h.programs.Starts()))
	}
}

// TestAGrantCoversOneInstallationAndOneToolOnly: the grant the user gave acme.mcptools at one revision for "echo" runs
// that call, and neither another tool, another extension, nor another revision of the same extension.
func TestAGrantCoversOneInstallationAndOneToolOnly(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.readyEcho()
	h.grantExtension(acmeExtension, "echo")
	ctx := context.Background()
	if _, err := h.host.Invoke(ctx, ExtensionCaller(acmeExtension, true, false), echoRef(), []byte(`{"n":1}`)); err != nil {
		t.Fatalf("granted call = %v", err)
	}
	refused := map[string]struct {
		installation ExtensionInstallation
		tool         string
	}{
		"another tool":      {acmeExtension, "break"},
		"another extension": {otherExtension, "echo"},
		"a reinstall":       {ExtensionInstallation{ID: acmeExtension.ID, Revision: "rev-2"}, "echo"},
	}
	for name, call := range refused {
		ref := ToolRef{ServerID: "echo", Tool: call.tool}
		if _, err := h.host.Invoke(ctx, ExtensionCaller(call.installation, true, false), ref, nil); !errors.Is(err, ErrCallRefused) {
			t.Fatalf("%s = %v, want refused", name, err)
		}
	}
	grants := h.ledger.Grants("echo")
	if len(grants) != 1 || grants[0].CallerKind != CallerExtension || grants[0].CallerID != acmeExtension.ID ||
		grants[0].Installation != acmeExtension.Revision || grants[0].Scope != GrantAlways {
		t.Fatalf("grants = %+v, want one lasting grant for acme.mcptools at rev-1", grants)
	}
}

// TestUninstallingAnExtensionDropsItsGrantsOnly: RevokeExtensionGrants removes the extension's grants of every
// installation and keeps the chat's and other extensions'.
func TestUninstallingAnExtensionDropsItsGrantsOnly(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.readyEcho()
	h.grantExtension(acmeExtension, "echo")
	h.grantExtension(ExtensionInstallation{ID: acmeExtension.ID, Revision: "rev-2"}, "echo")
	h.grantExtension(otherExtension, "echo")
	h.host.RevokeExtensionGrants(acmeExtension.ID)
	grants := h.ledger.Grants("echo")
	if len(grants) != 1 || grants[0].CallerID != otherExtension.ID {
		t.Fatalf("grants after the uninstall = %+v, want only acme.other's", grants)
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
	if _, err := h.host.Invoke(ctx, chat, echoRef(), nil); err != nil {
		t.Fatal(err)
	}
	acme := ExtensionCaller(acmeExtension, true, false)
	if _, err := h.host.Invoke(ctx, acme, echoRef(), nil); !errors.Is(err, ErrCallRefused) {
		t.Fatalf("extension after the chat's lasting grant = %v, want refused", err)
	}
	h.ledger.SetGrants("echo", nil)
	h.grantExtension(acmeExtension, "echo")
	if _, err := h.host.Invoke(ctx, chat, echoRef(), nil); err != nil || asker.asked() != 2 {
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
	if _, err := h.host.Invoke(ctx, background, echoRef(), nil); !errors.Is(err, ErrCallRefused) {
		t.Fatalf("background call without a grant = %v, want refused", err)
	}
	h.grantExtension(acmeExtension, "echo")
	if _, err := h.host.Invoke(ctx, background, echoRef(), nil); err != nil {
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
	_, err := h.host.Invoke(context.Background(), ExtensionCaller(acmeExtension, true, true), echoRef(), nil)
	if !errors.Is(err, ErrCallRefused) || !strings.Contains(err.Error(), privateDataRefusal) {
		t.Fatalf("Invoke after a private read = %v, want the private-data refusal", err)
	}
}

// TestAnExtensionNeverSeesTheLentCredential: the offer the user reads, the tool list and the call's answer all show
// the mark instead of the credential the server was lent.
func TestAnExtensionNeverSeesTheLentCredential(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.storeToken(h.approve("echo"), "arguments")
	h.listEcho()
	ctx := context.Background()
	offer, err := h.host.OfferExtensionAccess(ctx, "echo", "echo")
	if err != nil || strings.Contains(offer.Tool.Description, "arguments") || offer.Reaches != `Runs "`+echoProgram+`" "--stdio"` {
		t.Fatalf("offer = %+v, %v; want the scrubbed tool and the resolved program with its arguments", offer, err)
	}
	if err := h.host.GrantExtensionAccess(ctx, offer, acmeExtension, nil); err != nil {
		t.Fatal(err)
	}
	acme := ExtensionCaller(acmeExtension, true, false)
	result, err := h.host.Invoke(ctx, acme, echoRef(), []byte(`{"n":1}`))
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

// TestOpeningTheQuestionStartsNothingAndAcceptsNoHandEdit: a server written by hand and never approved is refused
// with the approval hint, and an approved one whose tools were never listed is refused too; neither starts.
func TestOpeningTheQuestionStartsNothingAndAcceptsNoHandEdit(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	ctx := context.Background()
	if _, err := h.host.OfferExtensionAccess(ctx, "echo", "echo"); !errors.Is(err, ErrApproveServerFirst) {
		t.Fatalf("offer of an unapproved server = %v, want ErrApproveServerFirst", err)
	}
	if _, ok := h.ledger.LaunchApproval("echo"); ok {
		t.Fatal("opening the question accepted the hand edit")
	}
	h.readyEcho()
	if _, err := h.host.OfferExtensionAccess(ctx, "echo", "echo"); !errors.Is(err, ErrListToolsFirst) {
		t.Fatalf("offer before the tools were listed = %v, want ErrListToolsFirst", err)
	}
	if starts := len(h.programs.Starts()); starts != 0 {
		t.Fatalf("opening the question started %d servers", starts)
	}
	h.listEcho()
	h.host.Retire("echo")
	if _, err := h.host.OfferExtensionAccess(ctx, "echo", "echo"); err != nil {
		t.Fatalf("offer from the known list = %v", err)
	}
	offer, _ := h.host.OfferExtensionAccess(ctx, "echo", "echo")
	if err := h.host.GrantExtensionAccess(ctx, offer, acmeExtension, nil); err != nil {
		t.Fatal(err)
	}
	if starts := len(h.programs.Starts()); starts != 1 {
		t.Fatalf("starts = %d, want only the user's own listing", starts)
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

// TestExtensionServersListOnlyTheExtensionsOwnGrants: the server list names the tools granted to the installation
// that asks, never another extension's.
func TestExtensionServersListOnlyTheExtensionsOwnGrants(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.readyEcho()
	h.grantExtension(acmeExtension, "echo")
	ctx := context.Background()
	acme, err := h.host.ExtensionServers(ctx, ExtensionCaller(acmeExtension, true, false))
	if err != nil || len(acme) != 1 || acme[0].ID != "echo" || !slices.Equal(acme[0].Granted, []string{"echo"}) {
		t.Fatalf("acme's servers = %+v, %v", acme, err)
	}
	other, err := h.host.ExtensionServers(ctx, ExtensionCaller(otherExtension, true, false))
	if err != nil || len(other) != 1 || len(other[0].Granted) != 0 {
		t.Fatalf("another extension's servers = %+v, %v; want no granted tools", other, err)
	}
}

// TestAGrantForAToolThatChangedSinceTheQuestionIsRefused: the grant binds the definition the question showed; a
// server that changed the tool meanwhile gets no grant.
func TestAGrantForAToolThatChangedSinceTheQuestionIsRefused(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.readyEcho()
	h.listEcho()
	ctx := context.Background()
	offer, err := h.host.OfferExtensionAccess(ctx, "echo", "echo")
	if err != nil {
		t.Fatal(err)
	}
	key := h.generationKey("echo")
	h.echo.redescribeEcho("Echo, changed while you were asked")
	waitUntil(t, "the tool list change retires the known list", func() bool {
		_, known := h.host.knownToolsOfKey("echo", key)
		return !known
	})
	h.listEcho()
	if err := h.host.GrantExtensionAccess(ctx, offer, acmeExtension, nil); !errors.Is(err, ErrChangedDuringApproval) {
		t.Fatalf("GrantExtensionAccess = %v, want ErrChangedDuringApproval", err)
	}
	if grants := h.ledger.Grants("echo"); len(grants) != 0 {
		t.Fatalf("grants = %+v, want none", grants)
	}
	if err := h.host.GrantExtensionAccess(ctx, offer, ExtensionInstallation{}, nil); !errors.Is(err, ErrNoExtension) {
		t.Fatalf("a grant for no extension = %v", err)
	}
}

// TestOfferingAccessToAnUnknownToolStoresNothing: the question is only offered for a tool the server lists.
func TestOfferingAccessToAnUnknownToolStoresNothing(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.readyEcho()
	h.listEcho()
	if _, err := h.host.OfferExtensionAccess(context.Background(), "echo", "missing"); !errors.Is(err, ErrUnknownTool) {
		t.Fatalf("offer = %v, want ErrUnknownTool", err)
	}
	if _, err := h.host.OfferExtensionAccess(context.Background(), "nope", "echo"); !errors.Is(err, ErrUnknownServer) {
		t.Fatalf("offer of an unknown server = %v, want ErrUnknownServer", err)
	}
}

// TestTheQuestionShowsTheEndpointWithoutItsQueryAndEscapesHiddenCharacters: an HTTP plan reads as its URL without the
// query, and a bidirectional mark in an argument is written out.
func TestTheQuestionShowsTheEndpointWithoutItsQueryAndEscapesHiddenCharacters(t *testing.T) {
	target := LaunchPlan{Target: nil, Program: nil}
	if planReach(target) != "" {
		t.Fatal("an empty plan reaches something")
	}
	if got := endpointWithoutQuery("https://mcp.example.com/mcp?team=a"); got != `"https://mcp.example.com/mcp" (its query is not shown)` {
		t.Fatalf("endpoint = %s", got)
	}
	h := newHostHarness(t, echoConfig)
	plan := h.plan("echo")
	plan.Args = []string{"a\u202eb"}
	if got := planReach(plan); !strings.Contains(got, `"a\u202eb"`) {
		t.Fatalf("reach = %s, want the bidirectional mark written out", got)
	}
}

// TestUninstallRevokesGrantsEvenWhenMCPJSONCannotBeRead: the grants come from the ledger, so a broken config keeps
// none of the removed extension's grants.
func TestUninstallRevokesGrantsEvenWhenMCPJSONCannotBeRead(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.readyEcho()
	h.grantExtension(acmeExtension, "echo")
	h.files.Seed(testConfigPath, []byte(`{"mcpServers":`))
	h.host.RevokeExtensionGrants(acmeExtension.ID)
	if grants := h.ledger.Grants("echo"); len(grants) != 0 {
		t.Fatalf("grants after the uninstall = %+v, want none", grants)
	}
}

// TestAnAllowStillInFlightWritesNothingAfterTheUninstall: the installation is checked under the grant lock, right
// before the write, so an extension removed while Allow was on its way gets no grant.
func TestAnAllowStillInFlightWritesNothingAfterTheUninstall(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.readyEcho()
	h.listEcho()
	offer, err := h.host.OfferExtensionAccess(context.Background(), "echo", "echo")
	if err != nil {
		t.Fatal(err)
	}
	var checkedUnderLock bool
	uninstalled := func(ExtensionInstallation) bool {
		checkedUnderLock = !h.host.grantsMu.TryLock()
		return false
	}
	if err := h.host.GrantExtensionAccess(context.Background(), offer, acmeExtension, uninstalled); !errors.Is(err, ErrExtensionGone) {
		t.Fatalf("grant after the uninstall = %v, want ErrExtensionGone", err)
	}
	if !checkedUnderLock || len(h.ledger.Grants("echo")) != 0 {
		t.Fatalf("checked under the lock %v, grants %+v; want the check under the lock and nothing stored", checkedUnderLock, h.ledger.Grants("echo"))
	}
}
