package toolservers

import (
	"context"
	"errors"
	"path/filepath"
	"sort"
)

// ErrPreviewExpired means the import preview the user saves is no longer held; preview the source again.
var ErrPreviewExpired = errors.New("the import preview expired; open it again")

// maxHeldPreviews is how many import previews the host keeps for a later save.
const maxHeldPreviews = 4

// ImportLocation is where one app keeps its server list.
type ImportLocation struct {
	Source ImportSource
	Title  string
	Path   string
}

// ImportLocations are the server lists of Claude Desktop, Cursor and VS Code for the user's OS. userConfig is the
// OS's per-user config folder (os.UserConfigDir), home the user's home folder.
func ImportLocations(home, userConfig string) []ImportLocation {
	return []ImportLocation{
		{Source: ImportClaudeDesktop, Title: "Claude Desktop", Path: filepath.Join(userConfig, "Claude", "claude_desktop_config.json")},
		{Source: ImportCursor, Title: "Cursor", Path: filepath.Join(home, ".cursor", "mcp.json")},
		{Source: ImportVSCode, Title: "VS Code", Path: filepath.Join(userConfig, "Code", "User", "mcp.json")},
	}
}

// PresentImportLocations are the locations whose file exists. A file that cannot be read is listed, so its row shows
// the error when opened.
func (h *Host) PresentImportLocations(locations []ImportLocation) []ImportLocation {
	var present []ImportLocation
	for _, location := range locations {
		if _, ok, _ := ReadImportSource(h.deps.File.files, location.Path); ok {
			present = append(present, location)
		}
	}
	return present
}

// PreviewImportFile reads an app's server list and previews it.
func (h *Host) PreviewImportFile(ctx context.Context, location ImportLocation) (string, ImportPreview, error) {
	data, present, err := ReadImportSource(h.deps.File.files, location.Path)
	if err == nil && !present {
		err = ErrPreviewExpired
	}
	if err != nil {
		return "", ImportPreview{}, err
	}
	return h.PreviewImportData(ctx, location.Source, data)
}

// PreviewImportData previews pasted or read JSON next to the servers already configured, and holds the preview under
// a token for SaveHeldImport. Nothing is written.
func (h *Host) PreviewImportData(ctx context.Context, source ImportSource, data []byte) (string, ImportPreview, error) {
	config, err := h.deps.File.Read()
	if err != nil {
		return "", ImportPreview{}, err
	}
	preview, err := PreviewImport(ctx, h.deps.Programs, source, data, config)
	if err != nil {
		return "", ImportPreview{}, err
	}
	h.holdPreview(preview)
	return preview.nonce, preview, nil
}

// holdPreview keeps a preview under its nonce until the user saves it or newer previews push it out.
func (h *Host) holdPreview(preview ImportPreview) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.previews[preview.nonce] = preview
	h.forgetOldPreviewsLocked(preview.nonce)
}

// forgetOldPreviewsLocked keeps the newest previews only. Nonces are random, so the order kept is arbitrary but bounded;
// a dropped preview is simply opened again.
func (h *Host) forgetOldPreviewsLocked(keep string) {
	if len(h.previews) <= maxHeldPreviews {
		return
	}
	nonces := make([]string, 0, len(h.previews))
	for nonce := range h.previews {
		if nonce != keep {
			nonces = append(nonces, nonce)
		}
	}
	sort.Strings(nonces)
	for _, nonce := range nonces[:len(h.previews)-maxHeldPreviews] {
		delete(h.previews, nonce)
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

// SaveHeldImport saves the preview held under token under the approval lock. Each imported server is approved only when
// its plan is still the one the preview showed; otherwise it waits for the user's explicit approval.
func (h *Host) SaveHeldImport(ctx context.Context, token string) (ImportPreview, error) {
	h.mu.Lock()
	preview, ok := h.previews[token]
	h.mu.Unlock()
	if !ok {
		return ImportPreview{}, ErrPreviewExpired
	}
	h.approvalMu.Lock()
	err := h.SaveImport(ctx, preview)
	h.approvalMu.Unlock()
	if err != nil {
		return ImportPreview{}, err
	}
	h.mu.Lock()
	delete(h.previews, token)
	h.mu.Unlock()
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
