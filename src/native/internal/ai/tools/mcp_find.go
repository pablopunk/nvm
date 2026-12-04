package tools

import (
	"context"
	"encoding/json"
	"fmt"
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

type mcpFindReply struct {
	Tools       []mcpFoundTool  `json:"tools"`
	MoreMatched int             `json:"moreMatched,omitempty"`
	Servers     []mcpServerNote `json:"servers,omitempty"`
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
		if status := mcpServerRefusal(server); status != "" {
			reply.addServerNote(server.ID, status)
			continue
		}
		snapshot := catalog.snapshot(server.ID, func() mcpServerSnapshot { return m.listServer(ctx, server.ID) })
		if snapshot.failure != "" {
			reply.addServerNote(server.ID, snapshot.failure)
			continue
		}
		for _, tool := range snapshot.tools {
			candidates = append(candidates, mcpCatalogTool{id: mcpIDOf(server.ID, tool.Name), serverID: server.ID, definition: tool})
		}
	}
	if in.Server != "" && len(serversToSearch(overviews, in.Server)) == 0 {
		reply.addServerNote(in.Server, "No MCP server has this id")
	}
	if err := ctx.Err(); err != nil {
		return agent.Result{}, err
	}
	reply.addTools(catalog, rankMCPTools(candidates, in.Query))
	encoded, err := json.Marshal(reply)
	if err != nil {
		return agent.Result{}, err
	}
	sources := reply.sources()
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
	tools, err := m.host.CatalogTools(startCtx, serverID)
	if err != nil {
		return mcpServerSnapshot{failure: clip("Its tools could not be listed: "+err.Error(), maxMCPStatusRunes)}
	}
	return mcpServerSnapshot{tools: tools}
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

func (r *mcpFindReply) addServerNote(serverID, status string) {
	if len(r.Servers) < maxMCPServerNotes {
		r.Servers = append(r.Servers, mcpServerNote{Server: serverID, Status: status})
	}
}

// addTools adds whole entries while they fit the count and the byte cap, mints the id of each usable one it shows, and
// counts the rest as more matches.
func (r *mcpFindReply) addTools(catalog *mcpTurnCatalog, ranked []mcpCatalogTool) {
	for index, tool := range ranked {
		entry := foundToolOf(tool)
		if len(r.Tools) == maxMCPFoundTools || !r.fitsWith(entry) {
			r.MoreMatched = len(ranked) - index
			return
		}
		r.Tools = append(r.Tools, entry)
		if entry.ID != "" {
			catalog.mint(tool)
		}
	}
}

func (r *mcpFindReply) fitsWith(entry mcpFoundTool) bool {
	trial := *r
	trial.Tools = append(append([]mcpFoundTool(nil), r.Tools...), entry)
	trial.MoreMatched = reservedMoreMatchedCount
	encoded, err := json.Marshal(trial)
	return err == nil && len(encoded) <= maxMCPFindReplyBytes
}

func foundToolOf(tool mcpCatalogTool) mcpFoundTool {
	entry := mcpFoundTool{
		Server: tool.serverID, Name: tool.definition.Name, Title: tool.definition.Title,
		Description: clipUTF8Bytes(tool.definition.Description, maxMCPDescriptionBytes),
	}
	if reason := mcpToolUnavailableReason(tool.definition); reason != "" {
		entry.Unavailable = reason
		return entry
	}
	entry.ID = tool.id
	return entry
}

// sources are the servers whose text or status the reply holds, in the order they appear.
func (r mcpFindReply) sources() []string {
	seen := map[string]bool{}
	var sources []string
	add := func(serverID string) {
		if !seen[serverID] {
			seen[serverID] = true
			sources = append(sources, serverID)
		}
	}
	for _, note := range r.Servers {
		add(note.Server)
	}
	for _, tool := range r.Tools {
		add(tool.Server)
	}
	return sources
}
