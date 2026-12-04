package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/features/toolservers"
)

// Discovery bounds (docs/mcp-plan.md 6.2): whole entries only, at most 8, inside a byte cap under the result cap.
const (
	maxMCPFoundTools       = 8
	maxMCPFindReplyBytes   = 12 << 10
	maxMCPDescriptionBytes = 1 << 10
	maxMCPServerNotes      = 16
	maxMCPStatusRunes      = 240
	mcpServerStartTimeout  = 30 * time.Second
	// reservedMoreMatchedCount stands in for the count of matches left out while entries are measured, so the count
	// still fits once it is known.
	reservedMoreMatchedCount = 1 << 20
	// reservedID stands in for the id an entry gets once it fits.
	reservedID = "t1048576"
)

const (
	mcpFindGuide     = "Pass an id to get_mcp_tool_schema to read its arguments, then to call_mcp_tool. The ids work in this turn only.\n"
	mcpFoundHeading  = "MCP tools found"
	mcpSchemaHeading = "Input schema of the MCP tool"
)

// mcpFoundTool is one search result. A tool that cannot be used has no id and says why.
type mcpFoundTool struct {
	ID          string `json:"id,omitempty"`
	Server      string `json:"server"`
	Name        string `json:"name"`
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
	Unavailable string `json:"unavailable,omitempty"`
}

// mcpServerNote names a server the search could not use and why.
type mcpServerNote struct {
	Server string `json:"server"`
	Status string `json:"status"`
}

// mcpFindReply is the search's answer. sources are the servers its text came from, in order, for the turn's private
// data; they are not part of the reply.
type mcpFindReply struct {
	Tools       []mcpFoundTool  `json:"tools"`
	MoreMatched int             `json:"moreMatched,omitempty"`
	Servers     []mcpServerNote `json:"servers,omitempty"`
	MoreServers int             `json:"moreServers,omitempty"`
	sources     []string
}

func (m mcpTools) runFind(ctx context.Context, args json.RawMessage) (agent.Result, error) {
	var in findMCPArgs
	if err := decodeArgs(args, &in); err != nil {
		return agent.Result{}, err
	}
	catalog, err := m.turns.of(ctx)
	if err != nil {
		return agent.Result{}, err
	}
	overviews, err := m.host.Overview(ctx)
	if err != nil {
		return agent.Result{}, fmt.Errorf("the MCP server list could not be read: %w", err)
	}
	var reply mcpFindReply
	var candidates []mcpCatalogTool
	for _, server := range serversToSearch(overviews, in.Server) {
		unverified := toolservers.SourceOf(server.ID, "", "")
		if status := mcpServerRefusal(server); status != "" {
			reply.addServerNote(server.ID, status, unverified)
			continue
		}
		snapshot := catalog.snapshot(server.ID, func() mcpServerSnapshot { return m.listServer(ctx, server.ID) })
		if snapshot.failure != "" {
			reply.addServerNote(server.ID, snapshot.failure, unverified)
			continue
		}
		for _, tool := range snapshot.catalog.Tools {
			candidates = append(candidates, catalogToolOf(snapshot.catalog, tool))
		}
	}
	if in.Server != "" && len(serversToSearch(overviews, in.Server)) == 0 {
		reply.addServerNote(in.Server, "No MCP server has this id", "")
	}
	if err := ctx.Err(); err != nil {
		return agent.Result{}, err
	}
	reply.addTools(catalog, rankMCPTools(candidates, in.Query))
	encoded, err := json.Marshal(reply)
	if err != nil {
		return agent.Result{}, err
	}
	sources := reply.sources
	return agent.Result{
		Text:    mcpFindGuide + agent.UntrustedContent(mcpFoundHeading, string(encoded)),
		Outcome: fmt.Sprintf("Found %d tools", len(reply.Tools)),
		Private: len(sources) > 0, PrivateSources: sources,
	}, nil
}

// listServer takes a server's snapshot: its known tool list, or the list of a fresh start bounded to 30 seconds.
func (m mcpTools) listServer(ctx context.Context, serverID string) mcpServerSnapshot {
	startCtx, cancel := context.WithTimeout(ctx, mcpServerStartTimeout)
	defer cancel()
	catalog, err := m.host.CatalogTools(startCtx, serverID)
	if err != nil {
		return mcpServerSnapshot{failure: clip("Its tools could not be listed: "+err.Error(), maxMCPStatusRunes)}
	}
	return mcpServerSnapshot{catalog: catalog}
}

func serversToSearch(overviews []toolservers.ServerOverview, serverID string) []toolservers.ServerOverview {
	if serverID == "" {
		return overviews
	}
	for _, server := range overviews {
		if server.ID == serverID {
			return []toolservers.ServerOverview{server}
		}
	}
	return nil
}

// mcpServerRefusal is why the chat may not start or use a server, or "" for one that is approved, enabled, bound and
// not failed. A refused server is reported and never started.
func mcpServerRefusal(server toolservers.ServerOverview) string {
	switch server.Status {
	case toolservers.StatusReady, toolservers.StatusIdle, toolservers.StatusStarting:
		return ""
	case toolservers.StatusDisabled:
		return "Disabled in MCP Servers"
	case toolservers.StatusNeedsApproval:
		return "Needs the user's approval in MCP Servers"
	case toolservers.StatusChanged:
		return "Changed since the user approved it; the user must approve it again in MCP Servers"
	case toolservers.StatusNeedsCredential:
		return "Needs a credential the user sets in MCP Servers"
	case toolservers.StatusNeedsBinding:
		return "Needs the user to bind its credential in MCP Servers"
	case toolservers.StatusNeedsSignIn:
		return "Needs the user to sign in from MCP Servers; only the user can start it"
	case toolservers.StatusSigningIn:
		return "The user is signing in from MCP Servers"
	case toolservers.StatusFailed:
		return clip("Failed to start; the user can test or edit it in MCP Servers. "+server.Reason, maxMCPStatusRunes)
	case toolservers.StatusUnavailable:
		return clip("Unavailable: "+server.Reason, maxMCPStatusRunes)
	}
	return "Not ready"
}

// rankMCPTools keeps the tools that match a word of query in their name, title or description, most matched words
// first; an empty query keeps every tool. Ties keep the servers' order.
func rankMCPTools(tools []mcpCatalogTool, query string) []mcpCatalogTool {
	words := strings.Fields(strings.ToLower(query))
	type scored struct {
		tool  mcpCatalogTool
		score int
	}
	var matched []scored
	for _, tool := range tools {
		text := strings.ToLower(tool.definition.Name + " " + tool.definition.Title + " " + tool.definition.Description)
		score := 0
		for _, word := range words {
			if strings.Contains(text, word) {
				score++
			}
		}
		if len(words) == 0 || score > 0 {
			matched = append(matched, scored{tool, score})
		}
	}
	sort.SliceStable(matched, func(i, j int) bool { return matched[i].score > matched[j].score })
	ranked := make([]mcpCatalogTool, 0, len(matched))
	for _, entry := range matched {
		ranked = append(ranked, entry.tool)
	}
	return ranked
}

// addServerNote adds a whole note while it fits the count and the reply's byte cap, and counts the rest.
func (r *mcpFindReply) addServerNote(serverID, status, source string) {
	note := mcpServerNote{Server: serverID, Status: status}
	trial := *r
	trial.Servers = append(append([]mcpServerNote(nil), r.Servers...), note)
	if len(r.Servers) == maxMCPServerNotes || !trial.fits() {
		r.MoreServers++
		return
	}
	r.Servers = trial.Servers
	r.addSource(source)
}

// addTools adds whole entries while they fit the count and the byte cap, issues the id of each usable one it shows,
// and counts the rest as more matches.
func (r *mcpFindReply) addTools(catalog *mcpTurnCatalog, ranked []mcpCatalogTool) {
	for index, tool := range ranked {
		entry := foundToolOf(tool)
		trial := *r
		trial.Tools = append(append([]mcpFoundTool(nil), r.Tools...), entry)
		if len(r.Tools) == maxMCPFoundTools || !trial.fits() {
			r.MoreMatched = len(ranked) - index
			return
		}
		if entry.Unavailable == "" {
			entry.ID = catalog.mint(tool)
		}
		r.Tools = append(r.Tools, entry)
		r.addSource(tool.source())
	}
}

// fits reports whether the reply stays within its byte cap, with room for any count of what was left out.
func (r mcpFindReply) fits() bool {
	r.MoreMatched, r.MoreServers = reservedMoreMatchedCount, reservedMoreMatchedCount
	r.Tools = append(append([]mcpFoundTool(nil), r.Tools...), mcpFoundTool{ID: reservedID})
	encoded, err := json.Marshal(r)
	return err == nil && len(encoded) <= maxMCPFindReplyBytes
}

func (r *mcpFindReply) addSource(source string) {
	if source != "" && !slices.Contains(r.sources, source) {
		r.sources = append(r.sources, source)
	}
}

func foundToolOf(tool mcpCatalogTool) mcpFoundTool {
	entry := mcpFoundTool{
		Server: tool.serverID, Name: tool.definition.Name, Title: tool.definition.Title,
		Description: clipUTF8Bytes(tool.definition.Description, maxMCPDescriptionBytes),
	}
	entry.Unavailable = mcpToolUnavailableReason(tool.definition)
	return entry
}
