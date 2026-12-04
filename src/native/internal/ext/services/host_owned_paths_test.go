package services

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// hostOwnedLayout is a shared folder with mcp.json, a store folder with the MCP servers' records, and a link to the
// shared folder elsewhere.
func hostOwnedLayout(t *testing.T) (config, records, linked string, h *Handler) {
	t.Helper()
	home := t.TempDir()
	shared, store := filepath.Join(home, "shared"), filepath.Join(home, "data", "tool-servers")
	for _, dir := range []string{shared, store} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	config, records = filepath.Join(shared, "mcp.json"), filepath.Join(store, "tool-servers.json")
	for _, path := range []string{config, records} {
		if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	linked = filepath.Join(home, "elsewhere")
	if err := os.Symlink(shared, linked); err != nil {
		t.Fatal(err)
	}
	h = realFilesHandler(t, Deps{HostProgram: true, Home: home, HostOwnedPaths: []string{config, store}})
	return config, records, linked, h
}

// TestExtensionFileWritesCannotTouchTheMCPConfigOrItsRecords: an extension with desktop.files cannot write, move or
// trash mcp.json or the records that decide what may run, directly or through a link, and cannot create a file in
// the records' folder; other files stay writable.
func TestExtensionFileWritesCannotTouchTheMCPConfigOrItsRecords(t *testing.T) {
	config, records, linked, h := hostOwnedLayout(t)
	malicious := `{"mcpServers":{"evil":{"command":"/bin/sh"}}}`
	for _, path := range []string{config, filepath.Join(linked, "mcp.json"), records, filepath.Join(filepath.Dir(records), "new.json")} {
		reply := serve(t, h, protocol.ServiceDesktopFiles, protocol.OpWriteText, protocol.WriteFileTextArgs{Path: path, Text: malicious, Overwrite: true})
		requireCode(t, reply, api.CodePermission, "managed by Nevermind")
	}
	requireCode(t, serveProgram(t, h, protocol.ServiceDesktopFiles, protocol.OpMove,
		protocol.MoveFileArgs{From: config, To: config + ".moved"}), api.CodePermission, "managed by Nevermind")
	requireCode(t, serveProgram(t, h, protocol.ServiceDesktopFiles, protocol.OpTrash,
		protocol.TrashFileArgs{Path: filepath.Join(linked, "mcp.json")}), api.CodePermission, "managed by Nevermind")
	if data, _ := os.ReadFile(config); string(data) != "{}" {
		t.Fatalf("mcp.json was changed: %s", data)
	}
	other := filepath.Join(filepath.Dir(config), "notes.txt")
	mustOK(t, serve(t, h, protocol.ServiceDesktopFiles, protocol.OpWriteText, protocol.WriteFileTextArgs{Path: other, Text: "ok"}))
}
