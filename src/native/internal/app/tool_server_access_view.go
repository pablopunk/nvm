package app

import (
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/features/toolservers"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/search"
)

// Rows and titles of the access question.
const (
	mcpAccessShowDetails = "Show Details"
	mcpAccessAllow       = "Allow"
	mcpAccessRefuse      = "Don’t Allow"
	mcpAccessTitle       = "Allow MCP Tool"
	mcpAccessDetailsName = "MCP tool access details"
)

// mcpAccessQuestionPage is the question an extension's request opens. Its rows are short, so none is ever cut; the
// extension, the tool and what the server runs are read whole on the details page, and Allow is offered only once the
// user has opened it.
type mcpAccessQuestionPage struct {
	read   bool
	reveal search.Host
}

func (p *App) mcpToolAccessView(host *toolservers.Host, identity any, requester mcpRequester, offer toolservers.AccessOffer) *palette.View {
	page := &mcpAccessQuestionPage{}
	details := mcpAccessDetails(requester, offer)
	showDetails := search.Item{
		ID: "mcp-tool-access:details", Title: mcpAccessShowDetails, Icon: "file-text",
		Actions: []search.Action{{Title: mcpAccessShowDetails, Dismiss: search.DismissNever, Run: func(h search.Host) {
			page.read, page.reveal = true, h
			h.Push(mcpAccessDetailsView(details))
		}}},
	}
	allow := search.Item{
		ID: "mcp-tool-access:allow", Title: mcpAccessAllow, Icon: "shield-check",
		Actions: []search.Action{{Title: mcpAccessAllow, Dismiss: search.DismissNever, Run: func(h search.Host) {
			p.grantMCPToolAccess(h, host, identity, requester, offer)
		}}},
	}
	refuse := search.Item{
		ID: "mcp-tool-access:refuse", Title: mcpAccessRefuse, Icon: "x",
		Actions: []search.Action{{Title: mcpAccessRefuse, Dismiss: search.DismissNever, Run: func(h search.Host) { h.Pop() }}},
	}
	return &palette.View{
		Title: mcpAccessTitle, Placeholder: "Allow an extension to use an MCP tool?",
		Search:   func(string) []search.Item { return page.rows(showDetails, allow, refuse) },
		OnReveal: page.refreshAfterReading,
	}
}

// rows offers Allow only after the details were opened.
func (page *mcpAccessQuestionPage) rows(showDetails, allow, refuse search.Item) []search.Item {
	if page.read {
		return []search.Item{allow, showDetails, refuse}
	}
	return []search.Item{showDetails, refuse}
}

func (page *mcpAccessQuestionPage) refreshAfterReading() {
	if page.reveal != nil {
		page.reveal.Refresh()
	}
}

// mcpAccessDetails is everything the user allows, each value quoted with invisible and bidirectional characters
// written out: the extension's title and id, the tool, the server and exactly what it runs or reaches.
func mcpAccessDetails(requester mcpRequester, offer toolservers.AccessOffer) string {
	return strings.Join([]string{
		mcpAccessQuestion(requester, offer) + "?",
		"",
		"Extension: " + strconv.QuoteToGraphic(requester.title) + " (" + strconv.QuoteToGraphic(requester.installation.ID) + ")",
		"Tool: " + strconv.QuoteToGraphic(offer.Tool.Name),
		"MCP server: " + strconv.QuoteToGraphic(offer.ServerID),
		offer.Reaches,
		"",
		"It may call this tool from now on, also in the background, until you revoke it in MCP Servers.",
	}, "\n")
}

// mcpAccessQuestion names the extension by its title and id and the tool by its name, each quoted with invisible and
// bidirectional characters written out, so neither can pass for something else.
func mcpAccessQuestion(requester mcpRequester, offer toolservers.AccessOffer) string {
	return "Allow " + strconv.QuoteToGraphic(requester.title) + " (" + strconv.QuoteToGraphic(requester.installation.ID) +
		") to use " + strconv.QuoteToGraphic(offer.Tool.Name)
}

// mcpAccessDetailsView is a read-only editor holding the whole details, as the palette shows long text: it wraps and
// scrolls, so nothing is cut.
func mcpAccessDetailsView(details string) *palette.View {
	text := details
	// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
	editor := new(ui.Handle)
	return &palette.View{Title: mcpAccessTitle, HideInput: true, Input: editor, Body: func(_ search.Host) {
		// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep text in a *ui.Signal and pass it
		// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
		ui.TextArea(&text).Bind(editor).Style(s.Grow(1), s.Margin(12), s.Padding(10), s.FontSize(13)).ReadOnly(true).Value(details).Label(mcpAccessDetailsName)
	}}
}
