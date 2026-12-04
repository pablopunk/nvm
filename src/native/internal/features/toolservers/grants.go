package toolservers

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// CallerKind is who calls a tool. Adapters derive it from the host side; a payload never declares it.
type CallerKind string

// Caller kinds of the invocation policy.
const (
	CallerChat       CallerKind = "chat"
	CallerCodeMode   CallerKind = "code-mode"
	CallerExtension  CallerKind = "extension"
	CallerBackground CallerKind = "background"
)

// Caller is one host-derived caller: its kind, the extension or job id, the installation of an extension, the chat it
// belongs to, whether the user is present, and whether its turn or run has read private data.
type Caller struct {
	Kind         CallerKind
	ID           string
	Installation string
	ChatID       string
	UserPresent  bool
	PrivateData  bool
}

func (c Caller) interactive() bool {
	return c.Kind == CallerChat || c.Kind == CallerCodeMode
}

// GrantScope is how far a grant reaches. There is no server-wide grant, and a one-time allow is not stored.
type GrantScope string

// Grant scopes.
const (
	GrantForChat GrantScope = "chat"
	GrantAlways  GrantScope = "always"
)

// ToolDefinition is one tool as its server listed it. Everything in it is untrusted server text.
type ToolDefinition struct {
	Name        string          `json:"name"`
	Title       string          `json:"title,omitempty"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"inputSchema,omitempty"`
	Annotations json.RawMessage `json:"annotations,omitempty"`
	Unavailable string          `json:"unavailable,omitempty"`
	// SourceFingerprint is set on a scrubbed copy: the Fingerprint of the definition as the server listed it. A turn
	// binds its handle to it, so redaction never decides whether a definition changed.
	SourceFingerprint string `json:"-"`
}

// Fingerprint hashes the name, description and input schema. A grant binds it, so a tool that changes what it says
// or accepts asks again.
func (t ToolDefinition) Fingerprint() string {
	encoded, _ := json.Marshal(struct {
		Name        string          `json:"name"`
		Description string          `json:"description"`
		InputSchema json.RawMessage `json:"inputSchema"`
	}{t.Name, t.Description, t.InputSchema})
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

// Grant allows one caller to call one tool of one server. It binds the launch fingerprint, the credential bindings
// and the tool definition it was given for; when any of them changes the grant no longer applies.
type Grant struct {
	ServerID   string     `json:"serverId"`
	Tool       string     `json:"tool"`
	CallerKind CallerKind `json:"callerKind"`
	CallerID   string     `json:"callerId,omitempty"`
	// Installation is the revision of the extension's files the grant was given to; another revision never uses it.
	Installation        string     `json:"installation,omitempty"`
	ChatID              string     `json:"chatId,omitempty"`
	Scope               GrantScope `json:"scope"`
	LaunchFingerprint   string     `json:"launchFingerprint"`
	BindingsFingerprint string     `json:"bindingsFingerprint"`
	ToolFingerprint     string     `json:"toolFingerprint"`
}

// grantContext is what a grant must still match at dispatch.
type grantContext struct {
	serverID            string
	tool                ToolDefinition
	launchFingerprint   string
	bindingsFingerprint string
}

// addGrant stores a grant for caller made under ctx.
func addGrant(ledger Ledger, ctx grantContext, caller Caller, scope GrantScope) {
	grant := Grant{
		ServerID: ctx.serverID, Tool: ctx.tool.Name, CallerKind: caller.Kind, CallerID: caller.ID,
		Installation: caller.Installation, Scope: scope,
		LaunchFingerprint: ctx.launchFingerprint, BindingsFingerprint: ctx.bindingsFingerprint,
		ToolFingerprint: ctx.tool.Fingerprint(),
	}
	if scope == GrantForChat {
		grant.ChatID = caller.ChatID
	}
	ledger.SetGrants(ctx.serverID, append(ledger.Grants(ctx.serverID), grant))
}

// hasGrant reports whether a stored grant still applies to caller under ctx.
func hasGrant(ledger Ledger, ctx grantContext, caller Caller) bool {
	for _, grant := range ledger.Grants(ctx.serverID) {
		if grantApplies(grant, ctx, caller) {
			return true
		}
	}
	return false
}

// mayHaveGrant reports whether a grant for the tool name exists under the server's current fingerprints, before the
// server has started and listed the tool's definition. Without one, a caller that never prompts is refused before
// anything starts.
func mayHaveGrant(ledger Ledger, ctx grantContext, caller Caller) bool {
	for _, grant := range ledger.Grants(ctx.serverID) {
		if grantCoversCaller(grant, ctx, caller) {
			return true
		}
	}
	return false
}

// holdsGrantForTool reports whether caller holds a lasting grant for the tool under any plan. It is the cheap first
// check for callers that never prompt; the grant must still match the server's current fingerprints at dispatch.
func holdsGrantForTool(ledger Ledger, ref ToolRef, caller Caller) bool {
	for _, grant := range ledger.Grants(ref.ServerID) {
		if grant.Tool == ref.Tool && grant.CallerKind == caller.Kind && grant.CallerID == caller.ID &&
			grant.Installation == caller.Installation && grant.Scope == GrantAlways {
			return true
		}
	}
	return false
}

func grantApplies(grant Grant, ctx grantContext, caller Caller) bool {
	return grantCoversCaller(grant, ctx, caller) && grant.ToolFingerprint == ctx.tool.Fingerprint()
}

func grantCoversCaller(grant Grant, ctx grantContext, caller Caller) bool {
	if grant.Tool != ctx.tool.Name || grant.LaunchFingerprint != ctx.launchFingerprint ||
		grant.BindingsFingerprint != ctx.bindingsFingerprint {
		return false
	}
	if caller.interactive() {
		isInteractiveGrant := grant.CallerKind == CallerChat || grant.CallerKind == CallerCodeMode
		return isInteractiveGrant && (grant.Scope == GrantAlways || grant.ChatID == caller.ChatID)
	}
	return grant.CallerKind == caller.Kind && grant.CallerID == caller.ID && grant.Installation == caller.Installation &&
		grant.Scope == GrantAlways
}
