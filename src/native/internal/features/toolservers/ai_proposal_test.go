package toolservers

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func echoProposal(id string) ProposedServer {
	return ProposedServer{ID: id, Command: "echo-mcp", Args: []string{"--stdio"}, Env: map[string]string{"MODE": "test"}}
}

// TestAnAIAddWritesNothingUntilTheUserSavesThePreview: the proposal is held as an import preview; mcp.json and the
// approvals are untouched until the Save of that preview, which approves the plan the question showed as an AI change.
func TestAnAIAddWritesNothingUntilTheUserSavesThePreview(t *testing.T) {
	h := newHostHarness(t, `{}`)
	ctx := context.Background()
	token, preview, err := h.host.PreviewProposal(ctx, echoProposal("echo"), false)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Source != ImportAIProposal || len(preview.Servers) != 1 || preview.Servers[0].Plan == nil {
		t.Fatalf("preview = %+v", preview)
	}
	if config, _ := h.file.Read(); len(config.Servers) != 0 {
		t.Fatalf("the proposal wrote mcp.json: %+v", config.Servers)
	}
	h.host.RecordHandEdits(ctx)
	if _, ok := h.ledger.LaunchApproval("echo"); ok {
		t.Fatal("a held proposal was approved before Save")
	}
	if _, err := h.host.SaveHeldImport(ctx, token); err != nil {
		t.Fatal(err)
	}
	approval, ok := h.ledger.LaunchApproval("echo")
	if !ok || approval.Pending || approval.Source != ApprovedByAIChange || approval.Fingerprint != preview.Servers[0].Plan.Fingerprint() {
		t.Fatalf("approval = %+v", approval)
	}
	if _, err := h.host.Start(ctx, "echo"); err != nil {
		t.Fatalf("the saved server did not start: %v", err)
	}
}

// TestAnAIAddOfARemoteServerNeedsTheUsersCredential: an HTTP proposal names its secret slot; the slot has no value
// until the user sets it, and the server says so.
func TestAnAIAddOfARemoteServerNeedsTheUsersCredential(t *testing.T) {
	h := newHostHarness(t, `{}`)
	ctx := context.Background()
	proposal := ProposedServer{ID: "linear", URL: "https://mcp.linear.app/mcp", Headers: map[string]string{"Authorization": "Bearer ${secret:api-key}"}}
	token, preview, err := h.host.PreviewProposal(ctx, proposal, false)
	if err != nil {
		t.Fatal(err)
	}
	server := preview.Servers[0]
	if server.Plan.Target == nil || server.Plan.Target.URL != "https://mcp.linear.app/mcp" {
		t.Fatalf("plan target = %+v", server.Plan.Target)
	}
	if len(server.NeedsValues) != 1 || server.NeedsValues[0] != (Reference{Kind: ReferenceSecret, Name: "api-key"}) {
		t.Fatalf("needs values = %+v", server.NeedsValues)
	}
	if _, err := h.host.SaveHeldImport(ctx, token); err != nil {
		t.Fatal(err)
	}
	overview := overviewOf(t, h, "linear")
	if overview.Status != StatusNeedsCredential || len(overview.Slots) != 1 || overview.Slots[0].State == SlotSet {
		t.Fatalf("overview = %+v", overview)
	}
}

// TestAnAIProposalNeverCarriesACredentialValue: a literal in a secret-looking env or header is refused, not moved.
func TestAnAIProposalNeverCarriesACredentialValue(t *testing.T) {
	h := newHostHarness(t, `{}`)
	for name, proposal := range map[string]ProposedServer{
		"env":    {ID: "one", Command: "echo-mcp", Env: map[string]string{"API_TOKEN": "sk-live-123"}},
		"header": {ID: "two", URL: "https://mcp.example.com/mcp", Headers: map[string]string{"Authorization": "Bearer sk-live-123"}},
	} {
		if _, _, err := h.host.PreviewProposal(context.Background(), proposal, false); !errors.Is(err, ErrProposalCredentialValue) {
			t.Fatalf("%s: err = %v, want ErrProposalCredentialValue", name, err)
		}
	}
	if len(h.host.previews) != 0 {
		t.Fatalf("a refused proposal was held: %+v", h.host.previews)
	}
}

// TestAnAIProposalIsRefusedForABadIDOrShape covers ids, taken ids, unknown edits and mixed transports.
func TestAnAIProposalIsRefusedForABadIDOrShape(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	ctx := context.Background()
	cases := []struct {
		name     string
		proposal ProposedServer
		edit     bool
		want     error
	}{
		{"bad id", echoProposal("Echo Server"), false, ErrProposalInvalidID},
		{"taken id", echoProposal("echo"), false, ErrProposalIDTaken},
		{"unknown edit", echoProposal("other"), true, ErrUnknownServer},
		{"both transports", ProposedServer{ID: "both", Command: "echo-mcp", URL: "https://mcp.example.com/mcp"}, false, ErrProposalTransport},
		{"neither", ProposedServer{ID: "none"}, false, ErrProposalTransport},
	}
	for _, c := range cases {
		if _, _, err := h.host.PreviewProposal(ctx, c.proposal, c.edit); !errors.Is(err, c.want) {
			t.Fatalf("%s: err = %v, want %v", c.name, err, c.want)
		}
	}
}

// TestAnAIEditReplacesTheTransportAndKeepsTheRest: the edit's Save writes the new command fields, keeps keys the AI
// does not set, retires what ran and approves the new plan.
func TestAnAIEditReplacesTheTransportAndKeepsTheRest(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	ctx := context.Background()
	h.approve("echo")
	edited := echoProposal("echo")
	edited.Args = []string{"--stdio", "--verbose"}
	token, preview, err := h.host.PreviewProposal(ctx, edited, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.host.SaveHeldImport(ctx, token); err != nil {
		t.Fatal(err)
	}
	entry, err := h.host.Entry("echo")
	if err != nil {
		t.Fatal(err)
	}
	var fields struct {
		Args   []string        `json:"args"`
		Editor json.RawMessage `json:"x-editor"`
	}
	if err := json.Unmarshal([]byte(entry), &fields); err != nil {
		t.Fatal(err)
	}
	if strings.Join(fields.Args, " ") != "--stdio --verbose" || fields.Editor == nil {
		t.Fatalf("entry = %s", entry)
	}
	if approval, _ := h.ledger.LaunchApproval("echo"); approval.Fingerprint != preview.Servers[0].Plan.Fingerprint() || approval.Source != ApprovedByAIChange {
		t.Fatalf("approval = %+v", approval)
	}
}

// TestAnAIEditOfAnEntryChangedSinceThePreviewIsRefused: a hand edit between the question and Save makes the save stale.
func TestAnAIEditOfAnEntryChangedSinceThePreviewIsRefused(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	ctx := context.Background()
	token, _, err := h.host.PreviewProposal(ctx, echoProposal("echo"), true)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.file.Update(func(editor *ConfigEditor) error { return editor.SetField("echo", "timeout", 30) }); err != nil {
		t.Fatal(err)
	}
	if _, err := h.host.SaveHeldImport(ctx, token); !errors.Is(err, ErrImportStale) {
		t.Fatalf("save = %v, want ErrImportStale", err)
	}
}

// TestAHeldProposalSavesOnceAndOnlyByItsToken: a wrong token and a second save of a consumed one are refused.
func TestAHeldProposalSavesOnceAndOnlyByItsToken(t *testing.T) {
	h := newHostHarness(t, `{}`)
	ctx := context.Background()
	token, _, err := h.host.PreviewProposal(ctx, echoProposal("echo"), false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.host.SaveHeldImport(ctx, token+"x"); !errors.Is(err, ErrPreviewExpired) {
		t.Fatalf("wrong token = %v, want ErrPreviewExpired", err)
	}
	if _, err := h.host.SaveHeldImport(ctx, token); err != nil {
		t.Fatal(err)
	}
	if _, err := h.host.SaveHeldImport(ctx, token); !errors.Is(err, ErrPreviewExpired) {
		t.Fatalf("second save = %v, want ErrPreviewExpired", err)
	}
}

// TestAnAIAddIsNeverAcceptedOnFirstSight: when the program is replaced between the question and Save, the save
// writes the entry but approves nothing, and no later refresh accepts it as a hand edit.
func TestAnAIAddIsNeverAcceptedOnFirstSight(t *testing.T) {
	h := newHostHarness(t, `{}`)
	ctx := context.Background()
	token, _, err := h.host.PreviewProposal(ctx, echoProposal("echo"), false)
	if err != nil {
		t.Fatal(err)
	}
	h.programs.Replace(echoProgram)
	if _, err := h.host.SaveHeldImport(ctx, token); err != nil {
		t.Fatal(err)
	}
	h.host.RecordHandEdits(ctx)
	if err := checkLaunchApproval(h.ledger, h.plan("echo")); err == nil {
		t.Fatal("an AI-written server was accepted without the user's approval of its plan")
	}
	if overview := overviewOf(t, h, "echo"); overview.Status != StatusNeedsApproval {
		t.Fatalf("status = %s, want needs approval", overview.Status)
	}
}

func overviewOf(t *testing.T, h *hostHarness, serverID string) ServerOverview {
	t.Helper()
	overviews, err := h.host.Overview(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, overview := range overviews {
		if overview.ID == serverID {
			return overview
		}
	}
	t.Fatalf("no server %q", serverID)
	return ServerOverview{}
}
