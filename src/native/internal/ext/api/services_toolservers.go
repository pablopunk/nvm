package api

// ToolServer is one MCP server of the user's mcp.json as the "MCP Servers" built-in lists it: host data only, never a
// credential value. Program is the resolved executable or the full endpoint, Args its arguments.
type ToolServer struct {
	ID        string `json:"id"`
	Transport string `json:"transport"`
	Summary   string `json:"summary"`
	// Status is one of the ToolServerStatus values; Reason says why a server is not ready.
	Status        ToolServerStatus `json:"status"`
	Reason        string           `json:"reason,omitempty"`
	ToolsKnown    bool             `json:"toolsKnown,omitempty"`
	ToolCount     int              `json:"toolCount,omitempty"`
	StandingGrant bool             `json:"standingGrant,omitempty"`
	Program       string           `json:"program,omitempty"`
	Args          []string         `json:"args,omitempty"`
	Credentials   []ToolServerSlot `json:"credentials,omitempty"`
}

// ToolServerStatus is what a server row says about it.
type ToolServerStatus string

// Statuses of a server.
const (
	ToolServerReady           ToolServerStatus = "ready"
	ToolServerStarting        ToolServerStatus = "starting"
	ToolServerIdle            ToolServerStatus = "idle"
	ToolServerFailed          ToolServerStatus = "failed"
	ToolServerNeedsCredential ToolServerStatus = "needs-credential"
	ToolServerNeedsBinding    ToolServerStatus = "needs-binding"
	ToolServerNeedsApproval   ToolServerStatus = "needs-approval"
	ToolServerChanged         ToolServerStatus = "changed-since-approval"
	ToolServerDisabled        ToolServerStatus = "disabled"
	ToolServerUnavailable     ToolServerStatus = "unavailable"
)

// ToolServerSlot is one credential reference of a server: a ${secret:<name>} or ${env:<NAME>}, the env variable or
// header it goes to, and whether a value is stored for the current plan ("set"), stored for an earlier plan
// ("needs-binding") or not stored ("missing").
type ToolServerSlot struct {
	Kind  string `json:"kind"`
	Name  string `json:"name"`
	Sink  string `json:"sink"`
	State string `json:"state"`
}

// ToolServerTool is one tool a server lists. Annotations are the server's own hints as plain words; they are
// untrusted and never allow a call.
type ToolServerTool struct {
	Name        string   `json:"name"`
	Title       string   `json:"title,omitempty"`
	Description string   `json:"description,omitempty"`
	Annotations []string `json:"annotations,omitempty"`
	Unavailable string   `json:"unavailable,omitempty"`
	Grants      int      `json:"grants,omitempty"`
}

// ToolServerGrant is one recorded permission for a caller to use a tool.
type ToolServerGrant struct {
	Tool       string `json:"tool"`
	CallerKind string `json:"callerKind"`
	CallerID   string `json:"callerId,omitempty"`
	ChatID     string `json:"chatId,omitempty"`
	Scope      string `json:"scope"`
}

// ToolServerImportSource is an app whose server list can be imported. Source names it for PreviewImport.
type ToolServerImportSource struct {
	Source string `json:"source"`
	Title  string `json:"title"`
}

// Sources PreviewImport takes besides the ones ImportSources lists: JSON the user pasted, and the command line or URL
// the user typed in "Add MCP server".
const (
	ToolServerSourcePasted = "pasted"
	ToolServerSourceTyped  = "typed"
)

// ToolServerImportPreview is what saving an import would do. Token names it for SaveImport.
type ToolServerImportPreview struct {
	Token   string                  `json:"token"`
	Servers []ToolServerImportEntry `json:"servers"`
}

// ToolServerImportEntry is one server of an import preview: its final id, exactly what will run, the credentials that
// still need values, the literal secrets that move to the keychain, and the grants the source proposed.
type ToolServerImportEntry struct {
	ID             string   `json:"id"`
	SourceKey      string   `json:"sourceKey"`
	Program        string   `json:"program,omitempty"`
	Args           []string `json:"args,omitempty"`
	PlanError      string   `json:"planError,omitempty"`
	NeedsValues    []string `json:"needsValues,omitempty"`
	MovedSecrets   []string `json:"movedSecrets,omitempty"`
	ProposedGrants []string `json:"proposedGrants,omitempty"`
	StandingGrant  bool     `json:"standingGrant,omitempty"`
}

// ToolServers manages the user's MCP servers. It is host-only: the built-in "MCP Servers" extension is its sole
// caller. Credentials are never read or written here; ActionToolServerCredential asks the user for them.
type ToolServers interface {
	List() ([]ToolServer, error)
	// Tools starts the server when it is not running and lists its tools.
	Tools(serverID string) ([]ToolServerTool, error)
	SetEnabled(serverID string, enabled bool) error
	// Approve approves the server's current program or endpoint.
	Approve(serverID string) error
	// Entry is the server's mcp.json entry; ReplaceEntry saves the user's edit of it and approves it.
	Entry(serverID string) (string, error)
	ReplaceEntry(serverID, entry string) error
	Remove(serverID string) error
	// UseExistingCredential lends a stored value to the server's current plan.
	UseExistingCredential(serverID, kind, name string) error
	Grants(serverID string) ([]ToolServerGrant, error)
	RevokeGrant(serverID string, grant ToolServerGrant) error
	ImportSources() ([]ToolServerImportSource, error)
	// PreviewImport previews an app's list, pasted JSON (ToolServerSourcePasted) or a typed command line or URL
	// (ToolServerSourceTyped). Nothing is written until SaveImport.
	PreviewImport(source, text string) (ToolServerImportPreview, error)
	// SaveImport saves the preview and approves what it showed. It returns the saved server ids.
	SaveImport(token string) ([]string, error)
}

// ToolServerCredential names the credential an ActionToolServerCredential asks for: a server and one of its
// references, Kind "secret" or "env".
type ToolServerCredential struct {
	Server string `json:"server"`
	Kind   string `json:"kind"`
	Name   string `json:"name"`
}

// Kinds of a tool server credential reference.
const (
	ToolServerCredentialSecret = "secret"
	ToolServerCredentialEnv    = "env"
)

// SetToolServerCredential returns the action that asks the user for a credential of an MCP server in a host-owned,
// masked prompt. The value goes to the keychain, bound to the server's current plan; the extension never sees it.
func SetToolServerCredential(title, server, kind, name string) Action {
	return Action{Kind: ActionToolServerCredential, Title: title, Icon: "key-round", Credential: &ToolServerCredential{Server: server, Kind: kind, Name: name}}
}
