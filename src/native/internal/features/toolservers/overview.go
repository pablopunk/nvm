package toolservers

import (
	"context"
	"errors"
	"net/url"
	"strings"
)

// Status is what the "MCP Servers" list says about one server.
type Status string

// Statuses, in the order a server goes through them: a server that is not ready says what it needs first.
const (
	StatusReady           Status = "ready"
	StatusStarting        Status = "starting"
	StatusIdle            Status = "idle"
	StatusFailed          Status = "failed"
	StatusNeedsCredential Status = "needs-credential"
	StatusNeedsBinding    Status = "needs-binding"
	StatusNeedsApproval   Status = "needs-approval"
	StatusChanged         Status = "changed-since-approval"
	StatusNeedsSignIn     Status = "needs-sign-in"
	StatusSigningIn       Status = "signing-in"
	StatusDisabled        Status = "disabled"
	StatusUnavailable     Status = "unavailable"
	// StatusChecking is a server the host has not looked at since it changed: the cached list shows it while the
	// fresh overview computes its plan.
	StatusChecking Status = "checking"
)

// Credential slot states: a value is stored and bound to the current plan, a value is stored but bound to another plan
// (bind it again with "Use existing credential"), or nothing is stored.
const (
	SlotSet          = "set"
	SlotNeedsBinding = "needs-binding"
	SlotMissing      = "missing"
)

// SlotState is one reference of a server's credential sink and whether it can be lent.
type SlotState struct {
	Sink      Sink
	Reference Reference
	State     string
}

// ServerOverview is one row of the server list: host data only, never a credential value.
type ServerOverview struct {
	ID        string
	Transport Transport
	// Summary is the executable or the URL's host.
	Summary       string
	Status        Status
	Reason        string
	ToolsKnown    bool
	ToolCount     int
	StandingGrant bool
	Slots         []SlotState
	Plan          *LaunchPlan
	// Token is PlanToken of the plan and timeout shown: what Approve and credential actions take back.
	Token string
	// SignIn is the OAuth sign-in state of a remote server that can sign in; NeedsClientID says its service needs a
	// client ID from the user before a sign-in can start.
	SignIn        SignInState
	NeedsClientID bool
	// StoredSignIn says the keychain holds tokens of a sign-in, valid or not: Sign Out can forget and revoke them.
	StoredSignIn bool
}

// knownTools is the tool list a server's last ready generation listed, for the launch fingerprint it ran with. The list
// paints from it until the server starts again.
type knownTools struct {
	launch string
	// key is the generation key the list was listed under: launch, credential bindings with their revisions, timeout.
	key   string
	tools []ToolDefinition
}

// maxFailureText caps the startup failure the list shows. It is untrusted server output.
const maxFailureText = 240

func startupFailureText(err error) string {
	text := strings.Join(strings.Fields(err.Error()), " ")
	if runes := []rune(text); len(runes) > maxFailureText {
		return string(runes[:maxFailureText]) + "…"
	}
	return text
}

// Overview accepts hand edits of mcp.json, then describes every configured server from one read of the file, which also
// keys the cached rows. It starts nothing.
func (h *Host) Overview(ctx context.Context) ([]ServerOverview, error) {
	h.RecordHandEdits(ctx)
	entries, err := h.deps.File.serverEntries()
	if err != nil {
		return nil, err
	}
	config, err := configFromServers(entries)
	if err != nil {
		return nil, err
	}
	overviews := make([]ServerOverview, 0, len(config.Servers))
	cache := map[string]cachedOverview{}
	for _, server := range config.Servers {
		overview := h.overviewOf(ctx, server)
		overviews = append(overviews, overview)
		cache[server.ID] = cachedOverview{key: overviewKey(server.ID, entries[server.ID]), overview: overview}
	}
	h.mu.Lock()
	h.overviews = cache
	h.mu.Unlock()
	return overviews, nil
}

func (h *Host) overviewOf(ctx context.Context, server ServerConfig) ServerOverview {
	overview := ServerOverview{ID: server.ID, Transport: server.Transport, Summary: configSummary(server)}
	if server.Unavailable != "" {
		overview.Status, overview.Reason = StatusUnavailable, server.Unavailable
		return overview
	}
	plan, err := BuildLaunchPlan(ctx, h.deps.Programs, server)
	if err != nil {
		overview.Status, overview.Reason = StatusUnavailable, err.Error()
		return overview
	}
	overview.Plan, overview.StandingGrant = &plan, plan.StandingGrant
	overview.Token = PlanToken(plan, server.Timeout)
	overview.Slots = h.slotStates(plan)
	overview.ToolsKnown, overview.ToolCount = h.knownToolCount(plan)
	overview.SignIn, overview.NeedsClientID = h.signInOverview(server, plan)
	overview.StoredSignIn = planTakesOAuth(plan) && h.hasStoredSignIn(server.ID)
	overview.Status, overview.Reason = h.statusOf(server, plan, overview.Slots, overview.SignIn)
	return overview
}

func (h *Host) statusOf(server ServerConfig, plan LaunchPlan, slots []SlotState, signIn SignInState) (Status, string) {
	if server.Disabled {
		return StatusDisabled, ""
	}
	if err := checkLaunchApproval(h.deps.Ledger, plan); errors.Is(err, ErrNotApproved) {
		return StatusNeedsApproval, ""
	} else if err != nil {
		return StatusChanged, ""
	}
	if status := slotsStatus(slots); status != "" {
		return status, ""
	}
	switch signIn {
	case SignInSigningIn:
		return StatusSigningIn, ""
	case SignInNeeded:
		return StatusNeedsSignIn, ""
	}
	return h.runtimeStatus(server, plan)
}

func slotsStatus(slots []SlotState) Status {
	var status Status
	for _, slot := range slots {
		switch slot.State {
		case SlotMissing:
			return StatusNeedsCredential
		case SlotNeedsBinding:
			status = StatusNeedsBinding
		}
	}
	return status
}

// runtimeStatus is the state of the server's live generation, or Failed while its restart record blocks it.
func (h *Host) runtimeStatus(server ServerConfig, plan LaunchPlan) (Status, string) {
	launch := plan.Fingerprint()
	key := preparedStart{server: server, launch: launch, bindings: bindingsFingerprint(h.deps.Ledger.CredentialBindings(server.ID), launch)}.key()
	h.mu.Lock()
	defer h.mu.Unlock()
	if gen := h.generations[server.ID]; gen != nil && gen.key == key {
		switch gen.state {
		case generationReady:
			return StatusReady, ""
		case generationStarting:
			return StatusStarting, ""
		}
	}
	if err := h.restartRecordLocked(server.ID, key).blocked(h.deps.Clock.Now()); err != nil {
		return StatusFailed, joinReason(h.failures[server.ID], err.Error())
	}
	return StatusIdle, ""
}

func joinReason(failure, refusal string) string {
	if failure == "" {
		return refusal
	}
	return failure + " (" + refusal + ")"
}

// slotStates says, for every reference of every credential sink, whether a value is stored and bound to this plan.
func (h *Host) slotStates(plan LaunchPlan) []SlotState {
	bindings := h.deps.Ledger.CredentialBindings(plan.ServerID)
	fingerprint := plan.Fingerprint()
	var states []SlotState
	for _, slot := range plan.Credentials {
		for _, reference := range slot.References {
			state := SlotState{Sink: slot.Sink, Reference: reference, State: SlotMissing}
			item, err := readCredentialItem(h.deps.Keychain, keychainAccount(plan.ServerID, reference))
			if err == nil {
				state.State = SlotNeedsBinding
				if binding, ok := findBinding(bindings, plan.ServerID, fingerprint, slot.Sink, reference); ok && binding.Revision == item.Revision {
					state.State = SlotSet
				}
			}
			states = append(states, state)
		}
	}
	return states
}

func (h *Host) knownToolCount(plan LaunchPlan) (bool, int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	known, ok := h.known[plan.ServerID]
	if !ok || known.launch != plan.Fingerprint() {
		return false, 0
	}
	return true, len(known.tools)
}

// KnownTools returns the tools the server's last ready generation of its current plan listed, without starting it.
func (h *Host) KnownTools(serverID string) ([]ToolDefinition, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	known, ok := h.known[serverID]
	return append([]ToolDefinition(nil), known.tools...), ok
}

// unreadableURLSummary stands for a configured URL that cannot be parsed, which may hold anything, credentials included.
const unreadableURLSummary = "(a URL that cannot be read)"

// configSummary is the executable of a local server or the host of a remote one, as configured. A URL that cannot be
// parsed is never shown.
func configSummary(server ServerConfig) string {
	if server.Transport == TransportHTTP {
		if parsed, err := url.Parse(server.URL); err == nil && parsed.Host != "" {
			return parsed.Host
		}
		return unreadableURLSummary
	}
	return server.Command
}
