package tools

import (
	"context"
	"errors"
	"runtime"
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

// mcpServerSnapshot is one server's tools as the turn first listed them, or why they could not be listed. A turn never
// replaces it, so every id it minted names one definition until the turn ends.
type mcpServerSnapshot struct {
	tools   []toolservers.ToolDefinition
	failure string
}

// mcpCatalogTool is what one id stands for: the server, the tool and the definition the turn found.
type mcpCatalogTool struct {
	id         string
	serverID   string
	definition toolservers.ToolDefinition
}

// mcpTurnCatalog is one turn's MCP catalog: the snapshot of each server it listed, the ids it minted, and the calls it
// attempted.
type mcpTurnCatalog struct {
	mu         sync.Mutex
	snapshots  map[string]mcpServerSnapshot
	ids        map[string]mcpCatalogTool
	dispatches int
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

// mint records id for a tool of the turn's snapshots, so a later call in this turn can name it.
func (c *mcpTurnCatalog) mint(tool mcpCatalogTool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ids[tool.id] = tool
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
	catalog := &mcpTurnCatalog{snapshots: map[string]mcpServerSnapshot{}, ids: map[string]mcpCatalogTool{}}
	c.byTurn[key] = catalog
	runtime.AddCleanup(handles, c.forget, key)
	return catalog, nil
}

func (c *mcpTurnCatalogs) forget(key weak.Pointer[agent.Handles]) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.byTurn, key)
}
