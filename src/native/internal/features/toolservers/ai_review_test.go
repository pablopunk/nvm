package toolservers

import (
	"context"
	"errors"
	"testing"
	"time"
)

// TestAnAIProposalRefusesEveryCredentialShape: credential-bearing arguments, a literal next to a placeholder in a
// sensitive header, token-like values and query values are refused; placeholders and an auth scheme are not.
func TestAnAIProposalRefusesEveryCredentialShape(t *testing.T) {
	h := newHostHarness(t, `{}`)
	ctx := context.Background()
	refused := map[string]ProposedServer{
		"flag with value":       {ID: "a", Command: "echo-mcp", Args: []string{"--api-key=sk-live-123"}},
		"flag then value":       {ID: "b", Command: "echo-mcp", Args: []string{"--token", "abc"}},
		"header flag":           {ID: "c", Command: "echo-mcp", Args: []string{"-H", "Authorization: Bearer abc"}},
		"bare token":            {ID: "d", Command: "echo-mcp", Args: []string{"sk1live2abcdefghijklmnop"}},
		"mixed header":          {ID: "e", URL: "https://mcp.example.com/mcp", Headers: map[string]string{"Authorization": "Bearer abc${secret:k}"}},
		"literal then scheme":   {ID: "f", URL: "https://mcp.example.com/mcp", Headers: map[string]string{"X-Api-Key": "key ${secret:k}"}},
		"mixed env":             {ID: "g", Command: "echo-mcp", Env: map[string]string{"API_TOKEN": "pre-${secret:k}"}},
		"token-like plain env":  {ID: "h", Command: "echo-mcp", Env: map[string]string{"MODE": "a1b2c3d4e5f6g7h8i9j0k1"}},
		"query placeholder":     {ID: "i", URL: "https://mcp.example.com/mcp?team=${env:TEAM}"},
		"query secret":          {ID: "j", URL: "https://mcp.example.com/mcp?team=${secret:k}"},
		"query token value":     {ID: "k", URL: "https://mcp.example.com/mcp?team=a1b2c3d4e5f6g7h8i9j0k1"},
		"query credential name": {ID: "l", URL: "https://mcp.example.com/mcp?session=abc"},
		"proxy auth scheme":     {ID: "m", URL: "https://mcp.example.com/mcp", Headers: map[string]string{"Proxy-Authorization": "Bearer ${secret:k}"}},
		"env in scheme form":    {ID: "n", URL: "https://mcp.example.com/mcp", Headers: map[string]string{"Authorization": "Bearer ${env:K}"}},
		"session header":        {ID: "o", URL: "https://mcp.example.com/mcp", Headers: map[string]string{"X-Session": "abc"}},
		"session flag":          {ID: "p", Command: "echo-mcp", Args: []string{"--session", "abc"}},
	}
	for name, proposal := range refused {
		if _, _, err := h.host.PreviewProposal(ctx, proposal, false); !errors.Is(err, ErrProposalCredentialValue) {
			t.Fatalf("%s: err = %v, want ErrProposalCredentialValue", name, err)
		}
	}
	allowed := ProposedServer{
		ID: "ok", URL: "https://mcp.example.com/mcp?team=alpha",
		Headers: map[string]string{"Authorization": "Bearer ${secret:k}", "X-Api-Key": "${secret:other}", "X-Session": "${env:SESSION}", "X-Team": "alpha"},
	}
	if err := checkProposalCredentials(allowed); err != nil {
		t.Fatalf("placeholders were refused: %v", err)
	}
}

// TestAnAIChangeOfAnEntryEditedSinceTheQuestionChangesNothing: enable, disable and remove each compare the entry the
// question showed inside the config transaction.
func TestAnAIChangeOfAnEntryEditedSinceTheQuestionChangesNothing(t *testing.T) {
	for _, kind := range []ServerChangeKind{ChangeEnable, ChangeDisable, ChangeRemove} {
		h := newHostHarness(t, echoConfig)
		ctx := context.Background()
		if kind == ChangeEnable {
			if err := h.host.SetEnabled(ctx, "echo", false); err != nil {
				t.Fatal(err)
			}
		}
		change, err := h.host.PrepareChange(ctx, "echo", kind)
		if err != nil {
			t.Fatal(err)
		}
		if err := h.file.Update(func(editor *ConfigEditor) error { return editor.SetField("echo", "args", []string{"--other"}) }); err != nil {
			t.Fatal(err)
		}
		if err := h.host.ApplyChange(ctx, change); !errors.Is(err, ErrPlanChanged) {
			t.Fatalf("%s after an edit = %v, want ErrPlanChanged", kind, err)
		}
		server, ok := mustRead(t, h).Server("echo")
		if !ok || server.Disabled != (kind == ChangeEnable) {
			t.Fatalf("%s changed the server anyway: %+v", kind, server)
		}
	}
}

// TestRemoveRunsUnderTheApprovalLock: while an import or approval of the id holds the lock, Remove waits, so no re-add
// interleaves with the deletion, the keychain cleanup and the tombstone.
func TestRemoveRunsUnderTheApprovalLock(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.host.approvalMu.Lock()
	done := make(chan error, 1)
	go func() { done <- h.host.Remove(context.Background(), "echo") }()
	select {
	case err := <-done:
		h.host.approvalMu.Unlock()
		t.Fatalf("Remove ran while the approval lock was held: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	if _, ok := mustRead(t, h).Server("echo"); !ok {
		t.Fatal("the entry went while the approval lock was held")
	}
	h.host.approvalMu.Unlock()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, ok := mustRead(t, h).Server("echo"); ok {
		t.Fatal("the server is still in mcp.json")
	}
}

// TestHeldPreviewTokensAreLongUniqueAndBoundToWhatWasShown: 128-bit tokens, a collision refused, and a save whose shown
// fingerprint is not the held preview's saves nothing.
func TestHeldPreviewTokensAreLongUniqueAndBoundToWhatWasShown(t *testing.T) {
	h := newHostHarness(t, `{}`)
	ctx := context.Background()
	token, _, err := h.host.PreviewProposal(ctx, echoProposal("echo"), false)
	if err != nil {
		t.Fatal(err)
	}
	if len(token) != 2*previewTokenBytes {
		t.Fatalf("token %q is shorter than 128 bits", token)
	}
	if _, err := h.host.SaveShownImport(ctx, token, "another fingerprint"); !errors.Is(err, ErrPreviewNotShown) {
		t.Fatalf("save of another fingerprint = %v, want ErrPreviewNotShown", err)
	}
	if config := mustRead(t, h); len(config.Servers) != 0 {
		t.Fatalf("a save of another fingerprint wrote %+v", config.Servers)
	}
	token, preview, err := h.host.PreviewProposal(ctx, echoProposal("echo"), false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.host.SaveShownImport(ctx, token, preview.Fingerprint()); err != nil {
		t.Fatal(err)
	}

	defer func(original func() string) { previewTokens = original }(previewTokens)
	previewTokens = func() string { return "same" }
	if _, _, err := h.host.PreviewProposal(ctx, echoProposal("other"), false); err != nil {
		t.Fatal(err)
	}
	if _, _, err := h.host.PreviewProposal(ctx, echoProposal("third"), false); !errors.Is(err, ErrPreviewTokenCollision) {
		t.Fatalf("a colliding token = %v, want ErrPreviewTokenCollision", err)
	}
}

// TestARefusedRemoveLeavesTheServerRunning: the stale-entry check comes before the server is retired, so a remove
// refused because the entry changed does not stop what runs.
func TestARefusedRemoveLeavesTheServerRunning(t *testing.T) {
	h := newHostHarness(t, `{"mcpServers": {"echo": {"command": "echo-mcp"}}}`)
	ctx := context.Background()
	h.approve("echo")
	if _, err := h.host.Start(ctx, "echo"); err != nil {
		t.Fatal(err)
	}
	remove, err := h.host.PrepareChange(ctx, "echo", ChangeRemove)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.file.Update(func(editor *ConfigEditor) error { return editor.SetField("echo", "timeout", 30) }); err != nil {
		t.Fatal(err)
	}
	if err := h.host.ApplyChange(ctx, remove); !errors.Is(err, ErrPlanChanged) {
		t.Fatalf("remove after an edit = %v, want ErrPlanChanged", err)
	}
	h.host.mu.Lock()
	running := h.host.generations["echo"] != nil
	h.host.mu.Unlock()
	if !running {
		t.Fatal("a refused remove retired the running server")
	}
}

// TestMaskingAndProposalChecksShareOneWordList: every word that masks an argument also marks a header as sensitive.
func TestMaskingAndProposalChecksShareOneWordList(t *testing.T) {
	for _, word := range credentialWords {
		if masked := MaskedArgs([]string{"--x-" + word, "value"}); masked[1] != MaskedArgMark {
			t.Fatalf("--x-%s did not mask its value", word)
		}
		header := map[string]string{"X-" + word: "literal"}
		if err := checkProposalCredentials(ProposedServer{ID: "a", URL: "https://mcp.example.com/mcp", Headers: header}); !errors.Is(err, ErrProposalCredentialValue) {
			t.Fatalf("header X-%s with a literal = %v, want refused", word, err)
		}
	}
}
