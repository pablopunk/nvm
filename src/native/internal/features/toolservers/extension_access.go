package toolservers

import (
	"context"
	"errors"
)

// ErrNoExtension refuses an extension grant that names no extension.
var ErrNoExtension = errors.New("the grant names no extension")

// ExtensionInstallation is one installed version of an extension: its id and the revision of its files. A grant binds
// both, so a reinstall, an update or an edit of the extension never inherits the grant of the version the user allowed.
type ExtensionInstallation struct {
	ID       string
	Revision string
}

// ExtensionCaller is the caller of an extension's call: always that installation of the extension, never the chat it
// may run under, so a chat's grants never reach it. It never prompts, in a palette run or in the background.
func ExtensionCaller(installation ExtensionInstallation, userPresent, privateData bool) Caller {
	return Caller{
		Kind: CallerExtension, ID: installation.ID, Installation: installation.Revision, UserPresent: userPresent,
		PrivateData: privateData,
	}
}

// ExtensionServer is one configured server as an extension may see it: its id and status, and the tools the user
// granted this installation under the server's current plan and credentials, their names scrubbed of every
// credential the server is lent. It carries no program, endpoint or credential.
type ExtensionServer struct {
	ID         string
	Status     Status
	ToolsKnown bool
	ToolCount  int
	Granted    []string
}

// ExtensionServers lists every configured server from the cached overview. Nothing starts; the granted tools of a
// server are read under its current plan, which reads files and the keychain but runs nothing.
func (h *Host) ExtensionServers(ctx context.Context, caller Caller) ([]ExtensionServer, error) {
	overviews, err := h.CachedOverview()
	if err != nil {
		return nil, err
	}
	servers := make([]ExtensionServer, 0, len(overviews))
	for _, overview := range overviews {
		server := ExtensionServer{ID: overview.ID, Status: overview.Status, ToolsKnown: overview.ToolsKnown, ToolCount: overview.ToolCount}
		if prepared, err := h.prepare(ctx, overview.ID); err == nil {
			server.Granted = scrubbedNames(h.grantedToolNames(overview.ID, prepared.launch, prepared.bindings, caller), h.secretsOf(prepared))
		}
		servers = append(servers, server)
	}
	return servers, nil
}

func scrubbedNames(names, secrets []string) []string {
	scrubbed := make([]string, 0, len(names))
	for _, name := range names {
		scrubbed = append(scrubbed, scrubText(name, secrets))
	}
	return scrubbed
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
	return grant.CallerKind == caller.Kind && grant.CallerID == caller.ID && grant.Installation == caller.Installation &&
		grant.Scope == GrantAlways && grant.LaunchFingerprint == launch && grant.BindingsFingerprint == bindings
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
	tools, known := h.listedTools(serverID, prepared.key())
	if !known && len(h.grantedToolNames(serverID, prepared.launch, prepared.bindings, caller)) > 0 {
		started, err := h.launch(ctx, prepared)
		if err != nil {
			return ExtensionToolList{}, scrubError(err, h.secretsOf(prepared))
		}
		tools, known = started.Tools, true
	}
	list := ExtensionToolList{Known: known, Granted: map[string]bool{}, Tools: scrubTools(tools, h.secretsOf(prepared))}
	for i, tool := range tools {
		if hasGrant(h.deps.Ledger, grantContext{serverID, tool, prepared.launch, prepared.bindings}, caller) {
			list.Granted[list.Tools[i].Name] = true
		}
	}
	return list, nil
}

// listedTools is what the host already knows of a server's tools under one generation key: the list its last ready
// generation gave, or the list of the generation that runs ready now. Nothing starts and nothing is sent.
func (h *Host) listedTools(serverID, key string) ([]ToolDefinition, bool) {
	if tools, known := h.knownToolsOfKey(serverID, key); known {
		return tools, true
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if gen, ok := h.generations[serverID]; ok && gen.key == key && gen.state == generationReady {
		return append([]ToolDefinition(nil), gen.tools...), true
	}
	return nil, false
}

// RevokeExtensionGrants drops every grant of an extension, whatever its installation, as its uninstall does. It reads
// the grants from the ledger alone, so an unreadable mcp.json keeps none of them.
func (h *Host) RevokeExtensionGrants(extensionID string) {
	h.grantsMu.Lock()
	defer h.grantsMu.Unlock()
	for _, serverID := range h.deps.Ledger.GrantedServers() {
		grants := h.deps.Ledger.Grants(serverID)
		kept := grants[:0:0]
		for _, grant := range grants {
			if grant.CallerKind != CallerExtension || grant.CallerID != extensionID {
				kept = append(kept, grant)
			}
		}
		if len(kept) != len(grants) {
			h.deps.Ledger.SetGrants(serverID, kept)
		}
	}
}
