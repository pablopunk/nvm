package toolservers

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Palette refusals.
var (
	ErrLiteralSecret      = errors.New("the entry holds a literal secret; use ${secret:<name>} and set it with Set credential")
	ErrChangedDuringEntry = errors.New("the server changed while the credential was typed; nothing was stored")
	ErrPlanChanged        = errors.New("the server changed since it was shown; review it and choose again")
)

// planMatching computes the server's current plan and refuses when it is not the plan the user was shown, named by its
// PlanToken, so a confirmation never applies to a program, endpoint or timeout the user did not see.
func (h *Host) planMatching(ctx context.Context, serverID, shown string) (LaunchPlan, error) {
	server, plan, err := h.serverAndPlan(ctx, serverID)
	if err != nil {
		return LaunchPlan{}, err
	}
	if shown == "" || PlanToken(plan, server.Timeout) != shown {
		return LaunchPlan{}, ErrPlanChanged
	}
	return plan, nil
}

// PlanToken names exactly what a row showed the user: the launch fingerprint and the call timeout. The launch fingerprint
// leaves the timeout out, so a timeout edit keeps credentials and approvals; a confirmation still never applies to a
// timeout the user did not see.
func PlanToken(plan LaunchPlan, timeout time.Duration) string {
	sum := sha256.Sum256([]byte(plan.Fingerprint() + "/" + timeout.String()))
	return hex.EncodeToString(sum[:])
}

// serverAndPlan reads the server as configured now and computes its plan.
func (h *Host) serverAndPlan(ctx context.Context, serverID string) (ServerConfig, LaunchPlan, error) {
	config, err := h.deps.File.Read()
	if err != nil {
		return ServerConfig{}, LaunchPlan{}, err
	}
	server, ok := config.Server(serverID)
	if !ok {
		return ServerConfig{}, LaunchPlan{}, fmt.Errorf("%w: %q", ErrUnknownServer, serverID)
	}
	plan, err := BuildLaunchPlan(ctx, h.deps.Programs, server)
	return server, plan, err
}

// SetEnabled turns a server on or off in mcp.json. Turning it off retires its generation. It approves nothing: a
// server that changed since approval stays so.
func (h *Host) SetEnabled(ctx context.Context, serverID string, enabled bool) error {
	h.RecordHandEdits(ctx)
	err := h.deps.File.Update(func(editor *ConfigEditor) error {
		if !editor.HasServer(serverID) {
			return fmt.Errorf("%w: %q", ErrUnknownServer, serverID)
		}
		if enabled {
			return editor.DeleteField(serverID, "disabled")
		}
		return editor.SetField(serverID, "disabled", true)
	})
	if err != nil {
		return err
	}
	if !enabled {
		h.Retire(serverID)
	}
	h.ResetFailures(serverID)
	return nil
}

// Approve is the user's explicit approval of the plan the row showed, named by its fingerprint: its program identity and
// its config. When the program or endpoint changed since, it approves nothing.
func (h *Host) Approve(ctx context.Context, serverID, shownPlan string) error {
	h.approvalMu.Lock()
	defer h.approvalMu.Unlock()
	plan, err := h.planMatching(ctx, serverID, shownPlan)
	if err != nil {
		return err
	}
	ApproveLaunch(h.deps.Ledger, plan, ApprovedInPalette)
	h.ResetFailures(serverID)
	return nil
}

// Entry returns a server's mcp.json entry, indented for the editor.
func (h *Host) Entry(serverID string) (string, error) {
	entries, err := h.deps.File.serverEntries()
	if err != nil {
		return "", err
	}
	raw, ok := entries[serverID]
	if !ok {
		return "", fmt.Errorf("%w: %q", ErrUnknownServer, serverID)
	}
	var indented bytes.Buffer
	if err := json.Indent(&indented, raw, "", "  "); err != nil {
		return "", err
	}
	return indented.String(), nil
}

// ReplaceEntry saves the user's edit of one server entry. The entry must parse and hold no literal secret. The edit is
// the user's own, so its config is accepted while it keeps the approved program identity; a new executable or endpoint
// waits for the user's explicit approval. No stored credential is lent to it until it is bound again.
func (h *Host) ReplaceEntry(ctx context.Context, serverID, text string) error {
	raw, err := validatedEntry(serverID, []byte(text))
	if err != nil {
		return err
	}
	err = h.deps.File.Update(func(editor *ConfigEditor) error {
		if !editor.HasServer(serverID) {
			return fmt.Errorf("%w: %q", ErrUnknownServer, serverID)
		}
		editor.putServer(serverID, raw)
		return nil
	})
	if err != nil {
		return err
	}
	h.Retire(serverID)
	h.ResetFailures(serverID)
	h.RecordHandEdits(ctx)
	return nil
}

// validatedEntry checks an edited entry: a JSON object the config accepts, with no literal secret, compacted.
func validatedEntry(serverID string, text []byte) (json.RawMessage, error) {
	var compact bytes.Buffer
	if err := json.Compact(&compact, text); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidConfig, err)
	}
	raw := json.RawMessage(compact.Bytes())
	if !isJSONObject(raw) {
		return nil, fmt.Errorf("%w: the entry must be a JSON object", ErrInvalidConfig)
	}
	if _, err := parseServer(serverID, raw); err != nil {
		return nil, err
	}
	if _, moved, err := moveLiteralSecrets(raw, "check"); err != nil || len(moved) > 0 {
		return nil, ErrLiteralSecret
	}
	return raw, nil
}

// Remove deletes a server: its generation, its mcp.json entry, its keychain items, bindings, grants and approval.
func (h *Host) Remove(ctx context.Context, serverID string) error {
	return h.removeServer(ctx, serverID, nil)
}

// removeServer is Remove, refused when expected is set and the entry is no longer that one; the running server is
// retired only once the config transaction accepted the entry, so a refused remove leaves it running. The whole transition runs
// under the approval lock that import saves and approvals of the same id take, so a re-add cannot interleave with the
// entry's deletion, the keychain cleanup and the tombstone.
func (h *Host) removeServer(ctx context.Context, serverID string, expected json.RawMessage) error {
	h.approvalMu.Lock()
	defer h.approvalMu.Unlock()
	references := h.referencesOf(ctx, serverID)
	err := h.deps.File.Update(func(editor *ConfigEditor) error {
		if expected != nil {
			if err := editor.requireEntry(serverID, expected); err != nil {
				return err
			}
		}
		editor.RemoveServer(serverID)
		return nil
	})
	if err != nil {
		return err
	}
	h.Retire(serverID)
	for _, reference := range append(references, oauthSessionReference, oauthClientReference) {
		_ = h.deps.Keychain.Delete(KeychainService, keychainAccount(serverID, reference))
	}
	h.deps.Ledger.ForgetServer(serverID)
	h.cancelSignIn(serverID)
	h.mu.Lock()
	delete(h.known, serverID)
	delete(h.failures, serverID)
	h.mu.Unlock()
	h.ResetFailures(serverID)
	return nil
}

// referencesOf is every reference the server's plan or bindings name, each once.
func (h *Host) referencesOf(ctx context.Context, serverID string) []Reference {
	seen := map[Reference]bool{}
	var references []Reference
	add := func(reference Reference) {
		if !seen[reference] {
			seen[reference] = true
			references = append(references, reference)
		}
	}
	for _, binding := range h.deps.Ledger.CredentialBindings(serverID) {
		add(binding.Reference)
	}
	if _, plan, err := h.serverAndPlan(ctx, serverID); err == nil {
		for _, slot := range plan.Credentials {
			for _, reference := range slot.References {
				add(reference)
			}
		}
	}
	return references
}

// Test clears the server's failure record and starts it, as the user's Test does, so a server stopped after repeated
// failures can run again. It returns the tools scrubbed for showing.
func (h *Host) Test(ctx context.Context, serverID string) ([]ToolDefinition, error) {
	h.RecordHandEdits(ctx)
	h.ResetFailures(serverID)
	return h.ListTools(ctx, serverID)
}
