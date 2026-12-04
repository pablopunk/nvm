package protocol

import "github.com/pablopunk/nvm/native/internal/ext/api"

// ServiceToolServers manages the user's MCP servers. It is the "MCP Servers" built-in's alone.
const ServiceToolServers = "toolServers"

// Operations of the toolServers service, which only built-in extensions may call. None takes a credential or raw
// config text.
const (
	OpToolServersList          = "list"
	OpToolServersRefresh       = "refresh"
	OpToolServersTools         = "tools"
	OpToolServersTest          = "test"
	OpToolServersSetEnabled    = "setEnabled"
	OpToolServersApprove       = "approve"
	OpToolServersRemove        = "remove"
	OpToolServersUseExisting   = "useExistingCredential"
	OpToolServersSignOut       = "signOut"
	OpToolServersGrants        = "grants"
	OpToolServersRevokeGrant   = "revokeGrant"
	OpToolServersImportSources = "importSources"
	OpToolServersPreviewImport = "previewImport"
	OpToolServersHeldImport    = "heldImport"
	OpToolServersSaveImport    = "saveImport"
)

// ToolServerArgs names the server an operation acts on and what it needs: Enabled for setEnabled, Plan for approve and
// useExistingCredential, Kind and Name for useExistingCredential, Grant for revokeGrant.
type ToolServerArgs struct {
	Server  string               `json:"server"`
	Enabled bool                 `json:"enabled,omitempty"`
	Plan    string               `json:"plan,omitempty"`
	Kind    string               `json:"kind,omitempty"`
	Name    string               `json:"name,omitempty"`
	Grant   *api.ToolServerGrant `json:"grant,omitempty"`
}

// ToolServerImportArgs is a previewImport (Source, another app) or a heldImport or saveImport (Token).
type ToolServerImportArgs struct {
	Source string `json:"source,omitempty"`
	Token  string `json:"token,omitempty"`
}

// ToolServerTestAnswer is the answer to test.
type ToolServerTestAnswer struct {
	Tools int `json:"tools"`
}

// ToolServerSavedAnswer is the answer to saveImport.
type ToolServerSavedAnswer struct {
	Servers []string `json:"servers"`
}
