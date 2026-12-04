package toolservers

import (
	"context"
	"errors"
)

// ErrNoExtension refuses an extension grant that names no extension.
var ErrNoExtension = errors.New("the grant names no extension")

// ExtensionCaller is the caller of an extension's call: always the extension itself, never the chat it may run under,
// so a chat's grants never reach it. It never prompts, in a palette run or in the background.
func ExtensionCaller(extensionID string, userPresent, privateData bool) Caller {
	return Caller{Kind: CallerExtension, ID: extensionID, UserPresent: userPresent, PrivateData: privateData}
}

// ExtensionServer is one configured server as an extension may see it: its id and status, and the tools the user
// granted this extension under the server's current plan and credentials. It carries no program, endpoint or credential.
type ExtensionServer struct {
	ID         string
	Status     Status
	ToolsKnown bool
	ToolCount  int
	Granted    []string
}

// ExtensionServers lists every configured server from the cached overview, so nothing starts and no file is hashed.
// A server whose plan the cache does not know yet lists no granted tools.
func (h *Host) ExtensionServers(extensionID string) ([]ExtensionServer, error) {
	overviews, err := h.CachedOverview()
	if err != nil {
		return nil, err
	}
	caller := ExtensionCaller(extensionID, false, false)
	servers := make([]ExtensionServer, 0, len(overviews))
	for _, overview := range overviews {
		server := ExtensionServer{ID: overview.ID, Status: overview.Status, ToolsKnown: overview.ToolsKnown, ToolCount: overview.ToolCount}
		if overview.Plan != nil {
			launch := overview.Plan.Fingerprint()
			bindings := bindingsFingerprint(h.deps.Ledger.CredentialBindings(overview.ID), launch)
			server.Granted = h.grantedToolNames(overview.ID, launch, bindings, caller)
		}
		servers = append(servers, server)
	}
	return servers, nil
}

func (h *Host) grantedToolNames(serverID, launch, bindings string, caller Caller) []string {
	var names []string
	for _, grant := range h.deps.Ledger.Grants(serverID) {
		if callerHoldsGrantUnder(grant, launch, bindings, caller) {
			names = append(names, grant.Tool)
		}
	}
	return names
}

func callerHoldsGrantUnder(grant Grant, launch, bindings string, caller Caller) bool {
	return grant.CallerKind == caller.Kind && grant.CallerID == caller.ID && grant.Scope == GrantAlways &&
		grant.LaunchFingerprint == launch && grant.BindingsFingerprint == bindings
}

// ExtensionToolList is a server's tools as an extension may see them, scrubbed of the server's credentials, and the
// tools it may call. Known is false when the server has not listed its tools under its current plan yet.
type ExtensionToolList struct {
	Tools   []ToolDefinition
	Granted map[string]bool
	Known   bool
}

// ExtensionTools lists a server's tools for an extension. The host lends a server's identity and credentials to an
// extension only after the user granted it one of the server's tools, so without such a grant nothing starts and the
// list is the one the server last gave the user.
func (h *Host) ExtensionTools(ctx context.Context, serverID string, caller Caller) (ExtensionToolList, error) {
	prepared, err := h.prepare(ctx, serverID)
	if err != nil {
		return ExtensionToolList{}, err
	}
	tools, known := h.knownToolsOfKey(serverID, prepared.key())
	if !known && len(h.grantedToolNames(serverID, prepared.launch, prepared.bindings, caller)) > 0 {
		started, err := h.launch(ctx, prepared)
		if err != nil {
			return ExtensionToolList{}, scrubError(err, prepared.secrets)
		}
		tools, known = started.Tools, true
	}
	list := ExtensionToolList{Known: known, Granted: map[string]bool{}, Tools: scrubTools(tools, prepared.secrets)}
	for _, tool := range tools {
		if hasGrant(h.deps.Ledger, grantContext{serverID, tool, prepared.launch, prepared.bindings}, caller) {
			list.Granted[tool.Name] = true
		}
	}
	return list, nil
}

// AccessOffer is the host-owned question of an extension's request for one tool: the server, what it runs and the
// tool as the user sees it, bound to the plan, credentials and definition the question shows.
type AccessOffer struct {
	ServerID string
	Summary  string
	Tool     ToolDefinition
	identity grantContext
}

// OfferExtensionAccess starts the server for the user, who chose the request, and finds the tool. Like opening MCP
// Servers, it first accepts what the user wrote in mcp.json by hand. Errors are scrubbed.
func (h *Host) OfferExtensionAccess(ctx context.Context, serverID, tool string) (AccessOffer, error) {
	h.RecordHandEdits(ctx)
	prepared, started, definition, err := h.startedTool(ctx, serverID, tool)
	if err != nil {
		return AccessOffer{}, err
	}
	return AccessOffer{
		ServerID: serverID, Summary: configSummary(prepared.server), Tool: scrubbedDefinition(definition, prepared.secrets),
		identity: grantContext{serverID, definition, started.LaunchFingerprint, started.BindingsFingerprint},
	}, nil
}

// GrantExtensionAccess stores the user's lasting grant of the offer for one extension. It checks again that the
// server's plan, credentials and tool definition are exactly those the question showed, and refuses otherwise.
func (h *Host) GrantExtensionAccess(ctx context.Context, offer AccessOffer, extensionID string) error {
	if extensionID == "" {
		return ErrNoExtension
	}
	_, started, definition, err := h.startedTool(ctx, offer.ServerID, offer.identity.tool.Name)
	if err != nil {
		return err
	}
	shown := offer.identity
	if started.LaunchFingerprint != shown.launchFingerprint || started.BindingsFingerprint != shown.bindingsFingerprint ||
		definition.Fingerprint() != shown.tool.Fingerprint() {
		return ErrChangedDuringApproval
	}
	caller := ExtensionCaller(extensionID, true, false)
	h.grantsMu.Lock()
	defer h.grantsMu.Unlock()
	if !hasGrant(h.deps.Ledger, shown, caller) {
		addGrant(h.deps.Ledger, shown, caller, GrantAlways)
	}
	return nil
}

func (h *Host) startedTool(ctx context.Context, serverID, tool string) (preparedStart, Started, ToolDefinition, error) {
	prepared, err := h.prepare(ctx, serverID)
	if err != nil {
		return preparedStart{}, Started{}, ToolDefinition{}, err
	}
	started, err := h.launch(ctx, prepared)
	if err == nil {
		started, err = h.refreshUnnotifiedTools(ctx, started)
	}
	if err != nil {
		return preparedStart{}, Started{}, ToolDefinition{}, scrubError(err, prepared.secrets)
	}
	definition, err := availableTool(started, tool)
	if err != nil {
		return preparedStart{}, Started{}, ToolDefinition{}, scrubError(err, prepared.secrets)
	}
	return prepared, started, definition, nil
}
