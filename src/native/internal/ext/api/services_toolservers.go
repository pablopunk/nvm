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
	// Plan names the program or endpoint this row shows. Approve, UseExistingCredential and the credential prompt
	// take it back and refuse when the server changed since, so a choice never applies to what the user did not see.
	Plan string `json:"plan,omitempty"`
	// SignIn is the OAuth sign-in state of a remote server that can sign in: "needs-sign-in", "signing-in" or
	// "signed-in"; empty for any other server. NeedsClientID says its sign-in service needs a client ID from the user
	// first. The tokens themselves never leave the host.
	SignIn        string `json:"signIn,omitempty"`
	NeedsClientID bool   `json:"needsClientId,omitempty"`
	// StoredSignIn says the keychain holds tokens of a sign-in of the server, valid or not; Sign Out forgets them.
	StoredSignIn bool `json:"storedSignIn,omitempty"`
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
	ToolServerNeedsSignIn     ToolServerStatus = "needs-sign-in"
	ToolServerSigningIn       ToolServerStatus = "signing-in"
	ToolServerDisabled        ToolServerStatus = "disabled"
	ToolServerUnavailable     ToolServerStatus = "unavailable"
	ToolServerChecking        ToolServerStatus = "checking"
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
// caller. It never carries a credential or raw config text: ActionToolServerCredential asks for credentials and
// ActionToolServerConfig takes typed, pasted or edited config, both in host-owned pages.
type ToolServers interface {
	// List paints at once from the last fresh overview; Refresh computes a fresh one.
	List() ([]ToolServer, error)
	Refresh() ([]ToolServer, error)
	// Tools starts the server when it is not running and lists its tools.
	Tools(serverID string) ([]ToolServerTool, error)
	// Test clears the server's failure record, starts it and returns how many tools it lists.
	Test(serverID string) (int, error)
	SetEnabled(serverID string, enabled bool) error
	// Approve approves the program or endpoint ToolServer.Plan named.
	Approve(serverID, plan string) error
	Remove(serverID string) error
	// UseExistingCredential lends a stored value to the plan ToolServer.Plan named.
	UseExistingCredential(serverID, plan, kind, name string) error
	// SignOut forgets a remote server's OAuth sign-in and asks its sign-in service to revoke the tokens. Signing in is
	// not an operation: only the user starts it, with the action SignInToolServer returns.
	SignOut(serverID string) error
	Grants(serverID string) ([]ToolServerGrant, error)
	RevokeGrant(serverID string, grant ToolServerGrant) error
	ImportSources() ([]ToolServerImportSource, error)
	// PreviewImport previews another app's list, read by the host. Nothing is written until SaveImport.
	PreviewImport(source string) (ToolServerImportPreview, error)
	// HeldImport is the preview the host holds under token, such as the one ActionToolServerConfig made.
	HeldImport(token string) (ToolServerImportPreview, error)
	// SaveImport saves the preview and approves what it showed. It returns the saved server ids.
	SaveImport(token string) ([]string, error)
}

// ToolServerCredential names the credential an ActionToolServerCredential asks for: a server and one of its
// references, Kind "secret", "env", "oauth" (sign-in) or "oauth-client".
type ToolServerCredential struct {
	Server string `json:"server"`
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	// Plan is ToolServer.Plan of the row; the host refuses the prompt when the server changed since.
	Plan string `json:"plan,omitempty"`
}

// Kinds of a tool server credential reference.
const (
	ToolServerCredentialSecret      = "secret"
	ToolServerCredentialEnv         = "env"
	ToolServerCredentialOAuth       = "oauth"
	ToolServerCredentialOAuthClient = "oauth-client"
)

// SignInToolServer returns the action that signs in to a remote MCP server in the browser; the host keeps the tokens.
func SignInToolServer(title, server, plan string) Action {
	return Action{Kind: ActionToolServerCredential, Title: title, Icon: "log-in", Credential: &ToolServerCredential{Server: server, Kind: ToolServerCredentialOAuth, Name: "session", Plan: plan}}
}

// SetToolServerClientID returns the action that asks for a remote MCP server's OAuth client ID in a masked prompt.
func SetToolServerClientID(title, server, plan string) Action {
	return Action{Kind: ActionToolServerCredential, Title: title, Icon: "id-card", Credential: &ToolServerCredential{Server: server, Kind: ToolServerCredentialOAuthClient, Name: "client", Plan: plan}}
}

// SetToolServerCredential returns the action that asks the user for a credential of an MCP server in a host-owned,
// masked prompt. The value goes to the keychain, bound to the server's current plan; the extension never sees it.
func SetToolServerCredential(title, server, plan, kind, name string) Action {
	return Action{Kind: ActionToolServerCredential, Title: title, Icon: "key-round", Credential: &ToolServerCredential{Server: server, Kind: kind, Name: name, Plan: plan}}
}

// Ops of ActionToolServerConfig: add takes a command line or URL, paste takes mcpServers JSON, and edit changes the
// mcp.json entry of the server Target names.
const (
	ToolServerConfigAdd   = "add"
	ToolServerConfigPaste = "paste"
	ToolServerConfigEdit  = "edit"
)

// ToolServerConfig returns the action that takes MCP server config in a host-owned editor, so the text, which may hold
// credentials, never reaches the extension. Add and paste preview it and then run preview with the arg "token" naming
// the held preview (see ToolServers.HeldImport); edit saves the entry of server and needs no preview.
func ToolServerConfig(title, op, server string, preview *ActionRef) Action {
	return Action{Kind: ActionToolServerConfig, Op: op, Title: title, Target: server, Ref: preview}
}
