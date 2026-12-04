package toolservers

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func (h *hostHarness) overview(serverID string) ServerOverview {
	h.t.Helper()
	overviews, err := h.host.Overview(context.Background())
	if err != nil {
		h.t.Fatal(err)
	}
	for _, overview := range overviews {
		if overview.ID == serverID {
			return overview
		}
	}
	h.t.Fatalf("no overview of %q in %+v", serverID, overviews)
	return ServerOverview{}
}

// TestOverviewAcceptsAHandAddedServerAndShowsWhatItNeeds: an entry the user wrote is accepted on first sight, as a hand
// edit; it then needs its credential, is idle once that is set, and ready with its tool count after Test.
func TestOverviewAcceptsAHandAddedServerAndShowsWhatItNeeds(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	overview := h.overview("echo")
	if overview.Status != StatusNeedsCredential || len(overview.Slots) != 1 || overview.Slots[0].State != SlotMissing {
		t.Fatalf("overview = %+v; want Needs credential with one missing slot", overview)
	}
	if approval, ok := h.ledger.LaunchApproval("echo"); !ok || approval.Source != ApprovedByHandEdit {
		t.Fatalf("approval = %+v, %v; want the hand-added server accepted", approval, ok)
	}
	h.storeToken(*overview.Plan, "t1")
	if status := h.overview("echo").Status; status != StatusIdle {
		t.Fatalf("status = %s; want idle once the credential is set", status)
	}
	if _, err := h.host.Test(context.Background(), "echo"); err != nil {
		t.Fatal(err)
	}
	ready := h.overview("echo")
	if ready.Status != StatusReady || !ready.ToolsKnown || ready.ToolCount != 3 {
		t.Fatalf("overview = %+v; want ready with three tools", ready)
	}
}

// TestReplacedProgramStaysChangedUntilApprovedInThePalette: the entry did not change, so a program replaced at the
// same path is not a hand edit and needs the user's approval of the new identity.
func TestReplacedProgramStaysChangedUntilApprovedInThePalette(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.storeToken(h.approve("echo"), "t1")
	h.programs.Replace(echoProgram)
	if status := h.overview("echo").Status; status != StatusChanged {
		t.Fatalf("status = %s; want changed since approval", status)
	}
	if err := h.host.Approve(context.Background(), "echo", h.plan("echo").Fingerprint()); err != nil {
		t.Fatal(err)
	}
	if approval, _ := h.ledger.LaunchApproval("echo"); approval.Source != ApprovedInPalette {
		t.Fatalf("approval = %+v; want approved in the palette", approval)
	}
	if status := h.overview("echo").Status; status != StatusNeedsBinding {
		t.Fatalf("status = %s; want needs binding: the stored credential is not lent to the new program", status)
	}
}

func TestStoreSecretRefusesWhenThePlanChangedWhileTyping(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.approve("echo")
	ctx := context.Background()
	target, err := h.host.OpenSecretEntry(ctx, "echo", h.plan("echo").Fingerprint(), tokenReference)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.host.ReplaceEntry(ctx, "echo", `{"command":"echo-mcp","args":["--other"],"env":{"ECHO_TOKEN":"${secret:token}"}}`); err != nil {
		t.Fatal(err)
	}
	if err := h.host.StoreSecret(ctx, target, []byte("typed")); !errors.Is(err, ErrChangedDuringEntry) {
		t.Fatalf("err = %v; want the change during entry refused", err)
	}
	if _, err := h.keychain.Get(KeychainService, keychainAccount("echo", tokenReference)); err == nil {
		t.Fatal("a credential was stored for a plan the prompt did not show")
	}
	fresh, err := h.host.OpenSecretEntry(ctx, "echo", h.plan("echo").Fingerprint(), tokenReference)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.host.StoreSecret(ctx, fresh, []byte("typed")); err != nil {
		t.Fatal(err)
	}
	if status := h.overview("echo").Status; status != StatusIdle {
		t.Fatalf("status = %s; want idle after the credential was stored", status)
	}
}

func TestReplaceEntryRefusesLiteralSecretsAndInvalidJSON(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	ctx := context.Background()
	for _, entry := range []string{`{"command":"echo-mcp","env":{"ECHO_TOKEN":"plain-secret"}}`, `{"command":`, `[]`} {
		if err := h.host.ReplaceEntry(ctx, "echo", entry); err == nil {
			t.Fatalf("entry %s was saved", entry)
		}
	}
	data, _ := h.files.ReadFile(testConfigPath)
	if strings.Contains(string(data), "plain-secret") {
		t.Fatal("a literal secret reached mcp.json")
	}
}

// TestTypedServerGoesThroughThePreviewAndIsApprovedOnSave: "Add MCP server" previews the typed command line, saves
// nothing until Save, then approves exactly the previewed plan and records the entry as the host's own write.
func TestTypedServerGoesThroughThePreviewAndIsApprovedOnSave(t *testing.T) {
	h := newHostHarness(t, `{"mcpServers":{}}`)
	ctx := context.Background()
	data, err := AddedServerJSON("echo-mcp --stdio")
	if err != nil {
		t.Fatal(err)
	}
	token, preview, err := h.host.PreviewImportData(ctx, ImportPasted, data)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Servers) != 1 || preview.Servers[0].ID != "echo-mcp" || preview.Servers[0].Plan == nil {
		t.Fatalf("preview = %+v; want one planned server echo-mcp", preview)
	}
	if config, _ := h.file.Read(); len(config.Servers) != 0 {
		t.Fatal("the preview wrote mcp.json")
	}
	if _, err := h.host.SaveHeldImport(ctx, token); err != nil {
		t.Fatal(err)
	}
	if approval, _ := h.ledger.LaunchApproval("echo-mcp"); approval.Source != ApprovedByImport {
		t.Fatalf("approval = %+v; want approved by the saved preview", approval)
	}
	if status := h.overview("echo-mcp").Status; status != StatusIdle {
		t.Fatalf("status = %s; want idle", status)
	}
	if _, err := h.host.SaveHeldImport(ctx, token); !errors.Is(err, ErrPreviewExpired) {
		t.Fatalf("err = %v; want a saved preview gone", err)
	}
}

func TestAddedServerJSONNamesServersAfterTheirPackageOrHost(t *testing.T) {
	cases := map[string]string{
		"npx -y @modelcontextprotocol/server-memory@2025.1.1": "server-memory",
		"/usr/local/bin/my-server --flag":                     "my-server",
		"https://mcp.linear.app/mcp":                          "mcp.linear.app",
	}
	for typed, want := range cases {
		data, err := AddedServerJSON(typed)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), `"`+want+`":`) {
			t.Fatalf("%q gave %s; want the server named %q", typed, data, want)
		}
	}
	if _, err := AddedServerJSON("   "); err == nil {
		t.Fatal("an empty command was accepted")
	}
}

func TestDisableRetiresAndRemoveForgetsEverything(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.readyEcho()
	ctx := context.Background()
	if _, err := h.host.Start(ctx, "echo"); err != nil {
		t.Fatal(err)
	}
	if err := h.host.SetEnabled(ctx, "echo", false); err != nil {
		t.Fatal(err)
	}
	if status := h.overview("echo").Status; status != StatusDisabled {
		t.Fatalf("status = %s; want disabled", status)
	}
	if _, err := h.host.Start(ctx, "echo"); !errors.Is(err, ErrServerDisabled) {
		t.Fatalf("err = %v; want a disabled server refused", err)
	}
	if err := h.host.Remove(ctx, "echo"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.keychain.Get(KeychainService, keychainAccount("echo", tokenReference)); err == nil {
		t.Fatal("the credential outlived its server")
	}
	if approval, ok := h.ledger.LaunchApproval("echo"); !ok || !approval.Removed || approval.Fingerprint != "" || approval.Identity == "" {
		t.Fatalf("approval = %+v, %v; want only a tombstone of the identity left", approval, ok)
	}
	if len(h.ledger.CredentialBindings("echo")) != 0 || len(h.ledger.Grants("echo")) != 0 {
		t.Fatal("bindings or grants outlived their server")
	}
	if config, _ := h.file.Read(); len(config.Servers) != 0 {
		t.Fatalf("servers = %+v; want none", config.Servers)
	}
}

func TestIdleSweepStopsOnlyServersIdlePastTheWindow(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.readyEcho()
	if _, err := h.host.Start(context.Background(), "echo"); err != nil {
		t.Fatal(err)
	}
	h.advance(IdleStopAfter - 1)
	if stopped := h.host.StopIdleServers(); stopped != 0 {
		t.Fatalf("stopped %d servers before the idle window ended", stopped)
	}
	h.advance(2)
	if stopped := h.host.StopIdleServers(); stopped != 1 {
		t.Fatalf("stopped %d servers; want the idle one", stopped)
	}
	if status := h.overview("echo").Status; status != StatusIdle {
		t.Fatalf("status = %s; want idle after the sweep", status)
	}
}
