package app

import (
	"context"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/grants"
	"github.com/pablopunk/nvm/native/internal/features/toolservers"
	"github.com/pablopunk/nvm/native/internal/search"
)

// toolAccessTimeout bounds the plan check behind one access question and the grant behind its Allow.
const toolAccessTimeout = 20 * time.Second

// Refusals of an access question.
const (
	mcpAccessNeedsEnabledExtension = "Only an enabled extension can ask for MCP tools"
	mcpAccessNeedsCapability       = "This extension did not declare the mcp capability in its manifest"
	mcpAccessExtensionChanged      = "The extension changed since you were asked; ask again from its view"
)

// mcpRequester is the extension that asks, as the question names it, and the installation its view was drawn by.
type mcpRequester struct {
	title        string
	installation toolservers.ExtensionInstallation
}

// askMCPToolAccess is the host-owned question of an extension's request to call one MCP tool, from a row the user
// chose. Only the enabled installation that drew the row, declaring mcp, may ask. The question is built from the
// server's approved plan and the tools the host already listed; nothing starts and no hand edit is accepted. It is
// worded by the host: the extension's title and id, the server's id and exactly what it runs or reaches, and the
// tool's name, each with invisible characters written out.
func (p *App) askMCPToolAccess(h search.Host, extID string, identity any, tool api.MCPToolRef) {
	requester, refusal := p.mcpRequesterOf(extID, identity)
	if refusal != "" {
		h.Toast(refusal)
		return
	}
	host := p.toolServerHost()
	if host == nil {
		h.Toast("MCP servers are not available in this build")
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), toolAccessTimeout)
		defer cancel()
		offer, err := host.OfferExtensionAccess(ctx, tool.Server, tool.Tool)
		p.onUI(func() {
			if err != nil {
				h.Toast(err.Error())
				return
			}
			h.Push(p.mcpToolAccessView(host, identity, requester, offer))
		})
	}()
}

func (p *App) mcpRequesterOf(extID string, identity any) (mcpRequester, string) {
	listing, ok := p.installedListing(extID)
	switch {
	case !ok || !listing.Enabled:
		return mcpRequester{}, mcpAccessNeedsEnabledExtension
	case !grants.Granted(listing.Capabilities)[api.CapabilityMCP]:
		return mcpRequester{}, mcpAccessNeedsCapability
	}
	revision, current := p.installationRevision(extID, identity)
	if !current {
		return mcpRequester{}, mcpAccessExtensionChanged
	}
	return mcpRequester{title: listing.Title, installation: toolservers.ExtensionInstallation{ID: extID, Revision: revision}}, ""
}

// stillInstalled reports, when the grant is written, whether the installation that asked is still the running one.
func (p *App) stillInstalled(identity any) func(toolservers.ExtensionInstallation) bool {
	return func(installation toolservers.ExtensionInstallation) bool {
		revision, current := p.installationRevision(installation.ID, identity)
		return current && revision == installation.Revision
	}
}

func (p *App) installationRevision(extID string, identity any) (string, bool) {
	m := p.extensionManager()
	if m == nil {
		return "", false
	}
	return m.InstallationRevision(extID, identity)
}

// grantMCPToolAccess checks that the installation that asked is still the one running, stores the grant off the UI
// thread, and goes back to the extension's view.
func (p *App) grantMCPToolAccess(h search.Host, host *toolservers.Host, identity any, requester mcpRequester, offer toolservers.AccessOffer) {
	if revision, current := p.installationRevision(requester.installation.ID, identity); !current || revision != requester.installation.Revision {
		h.Toast(mcpAccessExtensionChanged)
		h.Pop()
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), toolAccessTimeout)
		defer cancel()
		err := host.GrantExtensionAccess(ctx, offer, requester.installation, p.stillInstalled(identity))
		p.onUI(func() {
			if err != nil {
				h.Toast(err.Error())
				return
			}
			h.Toast("Access granted")
			h.Pop()
		})
	}()
}
