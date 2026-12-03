package protocol

import "github.com/pablopunk/nvm/native/internal/ext/api"

// ServiceToolServers manages the user's MCP servers. It is the "MCP Servers" built-in's alone.
const ServiceToolServers = "toolServers"

// Operations of the toolServers service, which only built-in extensions may call.
const (
	OpToolServersList          = "list"
	OpToolServersTools         = "tools"
	OpToolServersSetEnabled    = "setEnabled"
	OpToolServersApprove       = "approve"
	OpToolServersEntry         = "entry"
	OpToolServersReplaceEntry  = "replaceEntry"
	OpToolServersRemove        = "remove"
	OpToolServersUseExisting   = "useExistingCredential"
	OpToolServersGrants        = "grants"
	OpToolServersRevokeGrant   = "revokeGrant"
	OpToolServersImportSources = "importSources"
	OpToolServersPreviewImport = "previewImport"
	OpToolServersSaveImport    = "saveImport"
)

// ToolServerArgs names the server an operation acts on and what it needs: Enabled for setEnabled, Entry for
// replaceEntry, Kind and Name for useExistingCredential, Grant for revokeGrant.
type ToolServerArgs struct {
	Server  string               `json:"server"`
	Enabled bool                 `json:"enabled,omitempty"`
	Entry   string               `json:"entry,omitempty"`
	Kind    string               `json:"kind,omitempty"`
	Name    string               `json:"name,omitempty"`
	Grant   *api.ToolServerGrant `json:"grant,omitempty"`
}

// ToolServerImportArgs is a previewImport (Source and Text) or a saveImport (Token).
type ToolServerImportArgs struct {
	Source string `json:"source,omitempty"`
	Text   string `json:"text,omitempty"`
	Token  string `json:"token,omitempty"`
}

// ToolServerEntryAnswer is the answer to entry.
type ToolServerEntryAnswer struct {
	Entry string `json:"entry"`
}

// ToolServerSavedAnswer is the answer to saveImport.
type ToolServerSavedAnswer struct {
	Servers []string `json:"servers"`
}
