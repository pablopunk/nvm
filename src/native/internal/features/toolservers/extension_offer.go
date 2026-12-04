package toolservers

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// Refusals of an access question. Opening one never starts a server or accepts a hand edit: it is built from what
// the host already knows.
var (
	ErrApproveServerFirst = errors.New("the server is not approved: approve it in MCP Servers first")
	ErrListToolsFirst     = errors.New("the server's tools are not known yet: open its tools in MCP Servers first")
)

// AccessOffer is the host-owned question of an extension's request for one tool: the server, exactly what it runs or
// reaches, and the tool as the user sees it, bound to the plan, credentials and definition the question shows.
type AccessOffer struct {
	ServerID string
	// Reaches is the resolved program and its masked arguments, or the endpoint without its query, each part quoted
	// with invisible characters written out.
	Reaches  string
	Tool     ToolDefinition
	identity grantContext
}

// OfferExtensionAccess builds the question from the server's current approved plan and the tools the host already
// listed under it. A server that needs approval, or whose tools were never listed, is refused; nothing starts.
func (h *Host) OfferExtensionAccess(ctx context.Context, serverID, tool string) (AccessOffer, error) {
	prepared, definition, err := h.listedDefinition(ctx, serverID, tool)
	if err != nil {
		return AccessOffer{}, err
	}
	return AccessOffer{
		ServerID: serverID, Reaches: planReach(prepared.plan), Tool: scrubbedDefinition(definition, h.secretsOf(prepared)),
		identity: grantContext{serverID, definition, prepared.launch, prepared.bindings},
	}, nil
}

// ErrExtensionGone refuses a grant for an installation that is no longer the running one, such as one uninstalled
// while the question was open.
var ErrExtensionGone = errors.New("the extension changed or was removed since you were asked")

// GrantExtensionAccess stores the user's lasting grant of the offer for one installation of an extension. It checks
// again, without starting anything, that the server's plan, credentials and tool definition are exactly those the
// question showed, and refuses otherwise. stillInstalled is asked under the same lock as the grant write and as
// RevokeExtensionGrants, so an uninstall either refuses this grant or removes it after it is written.
func (h *Host) GrantExtensionAccess(ctx context.Context, offer AccessOffer, installation ExtensionInstallation, stillInstalled func(ExtensionInstallation) bool) error {
	if installation.ID == "" {
		return ErrNoExtension
	}
	shown := offer.identity
	prepared, definition, err := h.listedDefinition(ctx, offer.ServerID, shown.tool.Name)
	if err != nil {
		return err
	}
	if prepared.launch != shown.launchFingerprint || prepared.bindings != shown.bindingsFingerprint ||
		definition.Fingerprint() != shown.tool.Fingerprint() {
		return ErrChangedDuringApproval
	}
	caller := ExtensionCaller(installation, true, false)
	h.grantsMu.Lock()
	defer h.grantsMu.Unlock()
	if stillInstalled != nil && !stillInstalled(installation) {
		return ErrExtensionGone
	}
	if !hasGrant(h.deps.Ledger, shown, caller) {
		addGrant(h.deps.Ledger, shown, caller, GrantAlways)
	}
	return nil
}

func (h *Host) listedDefinition(ctx context.Context, serverID, tool string) (preparedStart, ToolDefinition, error) {
	prepared, err := h.prepare(ctx, serverID)
	if errors.Is(err, ErrNotApproved) || errors.Is(err, ErrChangedSinceApproval) {
		return preparedStart{}, ToolDefinition{}, ErrApproveServerFirst
	}
	if err != nil {
		return preparedStart{}, ToolDefinition{}, err
	}
	tools, known := h.listedTools(serverID, prepared.key())
	if !known {
		return preparedStart{}, ToolDefinition{}, ErrListToolsFirst
	}
	for _, definition := range tools {
		if definition.Name != tool {
			continue
		}
		if definition.Unavailable != "" {
			return preparedStart{}, ToolDefinition{}, fmt.Errorf("%w: %s", ErrToolUnavailable, scrubText(definition.Unavailable, h.secretsOf(prepared)))
		}
		return prepared, definition, nil
	}
	return preparedStart{}, ToolDefinition{}, fmt.Errorf("%w: %s", ErrUnknownTool, strconv.QuoteToGraphic(tool))
}

// planReach is what a plan runs or reaches as the question shows it: every part quoted on its own with invisible and
// bidirectional characters written out, credential-looking arguments masked, and an endpoint's query left out.
func planReach(plan LaunchPlan) string {
	if plan.Target != nil {
		return "Connects to " + endpointWithoutQuery(plan.Target.URL)
	}
	if plan.Program == nil {
		return ""
	}
	parts := []string{strconv.QuoteToGraphic(plan.Program.Path)}
	for _, arg := range MaskedArgs(plan.Args) {
		parts = append(parts, strconv.QuoteToGraphic(arg))
	}
	return "Runs " + strings.Join(parts, " ")
}

func endpointWithoutQuery(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return unreadableURLSummary
	}
	if parsed.RawQuery == "" && parsed.Fragment == "" {
		return strconv.QuoteToGraphic(parsed.String())
	}
	parsed.RawQuery, parsed.Fragment = "", ""
	return strconv.QuoteToGraphic(parsed.String()) + " (its query is not shown)"
}
