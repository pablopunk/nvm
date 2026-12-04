package services

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/platform/real"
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

// TestDownloadsCannotWriteTheMCPConfig: a download into mcp.json is refused before anything is fetched.
func TestDownloadsCannotWriteTheMCPConfig(t *testing.T) {
	config, _, linked, _ := hostOwnedLayout(t)
	port := fake.NewHTTP()
	h := desktopHandler(t, Deps{Files: real.NewPorts().FS, Network: port, HostOwnedPaths: []string{config}}, api.CapabilityNetwork, api.CapabilityDesktopFiles)
	for _, path := range []string{config, filepath.Join(linked, "mcp.json")} {
		reply := serve(t, h, protocol.ServiceNetwork, protocol.OpDownload, api.DownloadRequest{URL: "https://example.com/x", Path: path, Overwrite: true})
		requireCode(t, reply, api.CodePermission, "managed by Nevermind")
	}
	if len(port.Requests()) != 0 {
		t.Fatal("a refused download was fetched")
	}
}

// TestFoldersHoldingTheMCPConfigCannotBeReplacedOrTrashed: a parent folder of mcp.json or of the records cannot be
// moved, trashed or written over, so it cannot take them along.
func TestFoldersHoldingTheMCPConfigCannotBeReplacedOrTrashed(t *testing.T) {
	config, records, _, h := hostOwnedLayout(t)
	for _, parent := range []string{filepath.Dir(config), filepath.Dir(filepath.Dir(records))} {
		requireCode(t, serveProgram(t, h, protocol.ServiceDesktopFiles, protocol.OpMove,
			protocol.MoveFileArgs{From: parent, To: parent + "-moved"}), api.CodePermission, "managed by Nevermind")
		requireCode(t, serveProgram(t, h, protocol.ServiceDesktopFiles, protocol.OpTrash,
			protocol.TrashFileArgs{Path: parent}), api.CodePermission, "managed by Nevermind")
		requireCode(t, serve(t, h, protocol.ServiceDesktopFiles, protocol.OpWriteText,
			protocol.WriteFileTextArgs{Path: parent, Text: "x", Overwrite: true}), api.CodePermission, "managed by Nevermind")
	}
}

// TestFoldersAroundALinkedConfigAreProtected: when mcp.json is a link to a file elsewhere, the folders holding the link
// and those holding its target are both refused.
func TestFoldersAroundALinkedConfigAreProtected(t *testing.T) {
	home := t.TempDir()
	shared, elsewhere := filepath.Join(home, "shared"), filepath.Join(home, "dotfiles", "nvm")
	for _, dir := range []string{shared, elsewhere} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	target := filepath.Join(elsewhere, "mcp.json")
	if err := os.WriteFile(target, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(shared, "mcp.json")
	if err := os.Symlink(target, config); err != nil {
		t.Fatal(err)
	}
	h := realFilesHandler(t, Deps{HostProgram: true, Home: home, HostOwnedPaths: []string{config}})
	for _, folder := range []string{shared, elsewhere, filepath.Dir(elsewhere)} {
		requireCode(t, serveProgram(t, h, protocol.ServiceDesktopFiles, protocol.OpTrash,
			protocol.TrashFileArgs{Path: folder}), api.CodePermission, "managed by Nevermind")
	}
}
