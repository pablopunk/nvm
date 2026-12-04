package app

import (
	"context"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/grants"
	"github.com/pablopunk/nvm/native/internal/features/toolservers"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/search"
)

// toolAccessTimeout bounds the start of the server and the listing of its tools behind one access question.
const toolAccessTimeout = 45 * time.Second

// askMCPToolAccess is the host-owned question of an extension's request to call one MCP tool. Only an enabled
// extension that declares mcp may ask. The host starts the server for the user, who chose the request, finds the tool,
// and asks in its own words: the extension's title, the server's id and program, and the tool's name, never the
// extension's action title or the server's description. Allow stores a lasting grant for that extension alone.
func (p *App) askMCPToolAccess(h search.Host, extID string, tool api.MCPToolRef) {
	title, refusal := p.mcpRequester(extID)
	if refusal != "" {
		h.Toast(refusal)
		return
	}
	host := p.toolServerHost()
	if host == nil {
		h.Toast("MCP servers are not available in this build")
		return
	}
	h.Toast("Checking " + tool.Server + "…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), toolAccessTimeout)
		defer cancel()
		offer, err := host.OfferExtensionAccess(ctx, tool.Server, tool.Tool)
		p.onUI(func() {
			if err != nil {
				h.Toast(err.Error())
				return
			}
			h.Push(p.mcpToolAccessView(host, extID, title, offer))
		})
	}()
}

// mcpRequester is the title of the extension that asks, or why it may not ask.
func (p *App) mcpRequester(extID string) (title, refusal string) {
	listing, ok := p.installedListing(extID)
	switch {
	case !ok || !listing.Enabled:
		return "", "Only an enabled extension can ask for MCP tools"
	case !grants.Granted(listing.Capabilities)[api.CapabilityMCP]:
		return "", "This extension did not declare the mcp capability in its manifest"
	}
	return listing.Title, ""
}

func (p *App) mcpToolAccessView(host *toolservers.Host, extID, title string, offer toolservers.AccessOffer) *palette.View {
	allow := search.Item{
		ID: "mcp-tool-access:allow", Title: "Allow “" + title + "” to use “" + offer.Tool.Name + "”",
		Subtitle: "From the MCP server " + offer.ServerID + " (" + offer.Summary + "), also in the background, until you revoke it in MCP Servers",
		Icon:     "shield-check",
		Actions: []search.Action{{Title: "Allow", Dismiss: search.DismissNever, Run: func(h search.Host) {
			p.grantMCPToolAccess(h, host, extID, offer)
		}}},
	}
	refuse := search.Item{
		ID: "mcp-tool-access:refuse", Title: "Don’t Allow", Icon: "x",
		Actions: []search.Action{{Title: "Don’t Allow", Dismiss: search.DismissNever, Run: func(h search.Host) { h.Pop() }}},
	}
	return &palette.View{
		Title: "Allow MCP Tool", Placeholder: "Allow " + title + " to use " + offer.Tool.Name + "?",
		Search: func(string) []search.Item { return []search.Item{allow, refuse} },
	}
}

// grantMCPToolAccess stores the grant off the UI thread and goes back to the extension's view.
func (p *App) grantMCPToolAccess(h search.Host, host *toolservers.Host, extID string, offer toolservers.AccessOffer) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), toolAccessTimeout)
		defer cancel()
		err := host.GrantExtensionAccess(ctx, offer, extID)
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
