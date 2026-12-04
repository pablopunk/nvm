package tools

import (
	"context"
	"errors"
	"runtime"
	"strconv"
	"sync"
	"weak"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/features/toolservers"
)

// maxMCPDispatchesPerTurn bounds the MCP calls one turn may attempt; refused attempts count too.
const maxMCPDispatchesPerTurn = 20

var (
	errMCPOutsideTurn    = errors.New("MCP tools run only inside a chat turn")
	errMCPDispatchBudget = errors.New("this turn already made 20 MCP tool calls, the most one turn may make")
	errMCPUnknownID      = errors.New("no tool has this id in this turn: find it with find_mcp_tools in this turn first")
)

// mcpServerSnapshot is one server's catalog as the turn first listed it, or why it could not be listed. A turn never
// replaces it, so every id it minted names one identity until the turn ends.
type mcpServerSnapshot struct {
	catalog toolservers.Catalog
	failure string
}

// mcpCatalogTool is what one id stands for: the verified identity the turn found a tool under (server id, launch
// fingerprint, credential bindings) and the tool's scrubbed definition.
type mcpCatalogTool struct {
	serverID   string
	launch     string
	bindings   string
	definition toolservers.ToolDefinition
}

func catalogToolOf(catalog toolservers.Catalog, definition toolservers.ToolDefinition) mcpCatalogTool {
	return mcpCatalogTool{serverID: catalog.ServerID, launch: catalog.LaunchFingerprint, bindings: catalog.BindingsFingerprint, definition: definition}
}

// source names where the tool's text came from: its server under that launch plan and those credentials.
func (t mcpCatalogTool) source() string {
	return toolservers.SourceOf(t.serverID, t.launch, t.bindings)
}

// identity is the source and the hash of the definition as the server listed it, before redaction: the same identity
// found twice in a turn keeps its id.
func (t mcpCatalogTool) identity() string {
	return t.source() + ":" + t.definition.SourceFingerprint
}

// mcpTurnCatalog is one turn's MCP catalog: the snapshot of each server it listed, the opaque ids it issued, and the
// calls it attempted.
type mcpTurnCatalog struct {
	mu         sync.Mutex
	snapshots  map[string]mcpServerSnapshot
	ids        map[string]mcpCatalogTool
	byIdentity map[string]string
	issued     int
	dispatches int
}

func newMCPTurnCatalog() *mcpTurnCatalog {
	return &mcpTurnCatalog{snapshots: map[string]mcpServerSnapshot{}, ids: map[string]mcpCatalogTool{}, byIdentity: map[string]string{}}
}

// snapshot returns the server's snapshot, taking it with list the first time the turn asks.
func (c *mcpTurnCatalog) snapshot(serverID string, list func() mcpServerSnapshot) mcpServerSnapshot {
	c.mu.Lock()
	if snapshot, taken := c.snapshots[serverID]; taken {
		c.mu.Unlock()
		return snapshot
	}
	c.mu.Unlock()
	taken := list()
	c.mu.Lock()
	defer c.mu.Unlock()
	if earlier, ok := c.snapshots[serverID]; ok {
		return earlier
	}
	c.snapshots[serverID] = taken
	return taken
}

// mint issues the opaque id of a tool the turn showed, "t1", "t2" and so on: the host's own handle, never built from
// server text. One identity keeps one id for the rest of the turn.
func (c *mcpTurnCatalog) mint(tool mcpCatalogTool) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if id, issued := c.byIdentity[tool.identity()]; issued {
		return id
	}
	c.issued++
	id := "t" + strconv.Itoa(c.issued)
	c.ids[id], c.byIdentity[tool.identity()] = tool, id
	return id
}

// lookup returns the tool id names, when this turn minted it.
func (c *mcpTurnCatalog) lookup(id string) (mcpCatalogTool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	tool, minted := c.ids[id]
	if !minted {
		return mcpCatalogTool{}, errMCPUnknownID
	}
	return tool, nil
}

// admitDispatch counts one call attempt and refuses it past the turn's budget.
func (c *mcpTurnCatalog) admitDispatch() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.dispatches++
	if c.dispatches > maxMCPDispatchesPerTurn {
		return errMCPDispatchBudget
	}
	return nil
}

// mcpTurnCatalogs holds the catalog of each running turn, keyed by the turn's handles, which no other turn shares. A
// catalog is dropped once its turn's handles are collected.
type mcpTurnCatalogs struct {
	mu     sync.Mutex
	byTurn map[weak.Pointer[agent.Handles]]*mcpTurnCatalog
}

func newMCPTurnCatalogs() *mcpTurnCatalogs {
	return &mcpTurnCatalogs{byTurn: map[weak.Pointer[agent.Handles]]*mcpTurnCatalog{}}
}

// of returns the catalog of the turn ctx runs in.
func (c *mcpTurnCatalogs) of(ctx context.Context) (*mcpTurnCatalog, error) {
	handles := agent.HandlesFrom(ctx)
	if handles == nil {
		return nil, errMCPOutsideTurn
	}
	key := weak.Make(handles)
	c.mu.Lock()
	defer c.mu.Unlock()
	if catalog, ok := c.byTurn[key]; ok {
		return catalog, nil
	}
	catalog := newMCPTurnCatalog()
	c.byTurn[key] = catalog
	runtime.AddCleanup(handles, c.forget, key)
	return catalog, nil
}

func (c *mcpTurnCatalogs) forget(key weak.Pointer[agent.Handles]) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.byTurn, key)
}
