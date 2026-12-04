package toolservers

import (
	"context"
	"errors"
	"path/filepath"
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
	token, err := h.holdPreview(preview)
	if err != nil {
		return "", ImportPreview{}, err
	}
	return token, preview, nil
}
