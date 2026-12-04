package toolservers

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
)

// Refusals of a held preview's token.
var (
	ErrPreviewTokenCollision = errors.New("the preview could not get a token of its own; preview it again")
	ErrPreviewNotShown       = errors.New("the preview changed since it was shown; nothing was saved")
)

// previewTokenBytes is the size of a held preview's token: 128 random bits, so a token cannot be guessed.
const previewTokenBytes = 16

// previewTokens makes the tokens of held previews; tests replace it to force a collision.
var previewTokens = newPreviewToken

func newPreviewToken() string {
	var token [previewTokenBytes]byte
	_, _ = rand.Read(token[:])
	return hex.EncodeToString(token[:])
}

// holdPreview keeps a preview under a new random token until the user saves it or newer previews push it out. A token
// that is already held is refused rather than replaced.
func (h *Host) holdPreview(preview ImportPreview) (string, error) {
	token := previewTokens()
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, taken := h.previews[token]; taken {
		return "", ErrPreviewTokenCollision
	}
	h.previews[token] = preview
	h.forgetOldPreviewsLocked(token)
	return token, nil
}

// forgetOldPreviewsLocked keeps the newest previews only. Tokens are random, so the order kept is arbitrary but bounded;
// a dropped preview is simply opened again.
func (h *Host) forgetOldPreviewsLocked(keep string) {
	if len(h.previews) <= maxHeldPreviews {
		return
	}
	tokens := make([]string, 0, len(h.previews))
	for token := range h.previews {
		if token != keep {
			tokens = append(tokens, token)
		}
	}
	sort.Strings(tokens)
	for _, token := range tokens[:len(h.previews)-maxHeldPreviews] {
		delete(h.previews, token)
	}
}

// HeldImport returns the preview held under token.
func (h *Host) HeldImport(token string) (ImportPreview, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	preview, ok := h.previews[token]
	if !ok {
		return ImportPreview{}, ErrPreviewExpired
	}
	return preview, nil
}

// Fingerprint names exactly what a preview shows: each server's id, the entry it writes and replaces, its plan and the
// values it still needs.
func (p ImportPreview) Fingerprint() string {
	type shown struct {
		ID       string          `json:"id"`
		Entry    json.RawMessage `json:"entry"`
		Replaces json.RawMessage `json:"replaces,omitempty"`
		Plan     string          `json:"plan,omitempty"`
		Needs    []Reference     `json:"needs,omitempty"`
	}
	servers := make([]shown, 0, len(p.Servers))
	for _, server := range p.Servers {
		entry := shown{ID: server.ID, Entry: server.entry, Replaces: server.replaces, Needs: server.NeedsValues}
		if server.Plan != nil {
			entry.Plan = server.Plan.Fingerprint()
		}
		servers = append(servers, entry)
	}
	encoded, _ := json.Marshal(struct {
		Source  ImportSource `json:"source"`
		Nonce   string       `json:"nonce"`
		Servers []shown      `json:"servers"`
	}{p.Source, p.nonce, servers})
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

// SaveHeldImport saves the preview held under token, as the palette's Save does.
func (h *Host) SaveHeldImport(ctx context.Context, token string) (ImportPreview, error) {
	return h.saveHeld(ctx, token, "")
}

// SaveShownImport saves the preview held under token only when it is the one whose Fingerprint the user was shown.
func (h *Host) SaveShownImport(ctx context.Context, token, shown string) (ImportPreview, error) {
	if shown == "" {
		return ImportPreview{}, ErrPreviewNotShown
	}
	return h.saveHeld(ctx, token, shown)
}

// saveHeld consumes the preview held under token, so a token saves once, and saves it under the approval lock. Each
// imported server is approved only when its plan is still the one the preview showed; otherwise it waits for the
// user's explicit approval. A save that fails puts the preview back, so the same Save can complete it.
func (h *Host) saveHeld(ctx context.Context, token, shown string) (ImportPreview, error) {
	h.mu.Lock()
	preview, ok := h.previews[token]
	if ok {
		delete(h.previews, token)
	}
	h.mu.Unlock()
	if !ok {
		return ImportPreview{}, ErrPreviewExpired
	}
	if shown != "" && preview.Fingerprint() != shown {
		return ImportPreview{}, ErrPreviewNotShown
	}
	h.approvalMu.Lock()
	err := h.SaveImport(ctx, preview)
	h.approvalMu.Unlock()
	if err != nil {
		h.mu.Lock()
		h.previews[token] = preview
		h.mu.Unlock()
		return ImportPreview{}, err
	}
	h.retireReplacedServers(preview)
	return preview, nil
}

// retireReplacedServers stops what ran under the entries a saved preview replaced, so the next call starts the saved
// plan.
func (h *Host) retireReplacedServers(preview ImportPreview) {
	for _, server := range preview.Servers {
		if server.replaces != nil {
			h.Retire(server.ID)
			h.ResetFailures(server.ID)
		}
	}
}
