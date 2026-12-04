package toolservers

import (
	"context"
	"errors"
	"fmt"
)

// ServerChangeKind is a change of one server the AI may propose besides add and edit.
type ServerChangeKind string

// The changes. Each one asks the user first; enable is bound to the plan the question showed.
const (
	ChangeEnable  ServerChangeKind = "enable"
	ChangeDisable ServerChangeKind = "disable"
	ChangeRemove  ServerChangeKind = "remove"
)

// ErrUnknownChange is a change kind the host does not make.
var ErrUnknownChange = errors.New("the change is enable, disable or remove")

// PreparedChange is one change the host described from its own data before the user is asked: the server, what it runs
// or reaches (its plan, when it can be computed) and, for enable, the PlanToken the question showed.
type PreparedChange struct {
	ServerID string
	Kind     ServerChangeKind
	Plan     *LaunchPlan
	// Summary is the configured executable or host, for a server whose plan cannot be computed.
	Summary string
	Token   string
}

// PrepareChange describes a change of a configured server for the question. Enable needs a plan that can run, so the
// user approves turning on exactly that program or endpoint; disable and remove work on any listed server.
func (h *Host) PrepareChange(ctx context.Context, serverID string, kind ServerChangeKind) (PreparedChange, error) {
	if kind != ChangeEnable && kind != ChangeDisable && kind != ChangeRemove {
		return PreparedChange{}, ErrUnknownChange
	}
	config, err := h.deps.File.Read()
	if err != nil {
		return PreparedChange{}, err
	}
	server, ok := config.Server(serverID)
	if !ok {
		return PreparedChange{}, fmt.Errorf("%w: %q", ErrUnknownServer, serverID)
	}
	change := PreparedChange{ServerID: serverID, Kind: kind, Summary: configSummary(server)}
	plan, err := BuildLaunchPlan(ctx, h.deps.Programs, server)
	switch {
	case err == nil:
		change.Plan, change.Token = &plan, PlanToken(plan, server.Timeout)
	case kind == ChangeEnable:
		return PreparedChange{}, err
	}
	return change, nil
}

// ApplyChange makes a change the user allowed. Enable turns on only the plan the question showed and approves
// nothing: a server that changed since approval still waits for the user's approval in MCP Servers.
func (h *Host) ApplyChange(ctx context.Context, change PreparedChange) error {
	switch change.Kind {
	case ChangeEnable:
		if _, err := h.planMatching(ctx, change.ServerID, change.Token); err != nil {
			return err
		}
		return h.SetEnabled(ctx, change.ServerID, true)
	case ChangeDisable:
		return h.SetEnabled(ctx, change.ServerID, false)
	case ChangeRemove:
		if err := h.requireServer(change.ServerID); err != nil {
			return err
		}
		return h.Remove(ctx, change.ServerID)
	}
	return ErrUnknownChange
}

// requireServer refuses a server mcp.json no longer lists.
func (h *Host) requireServer(serverID string) error {
	entries, err := h.deps.File.serverEntries()
	if err != nil {
		return err
	}
	if _, ok := entries[serverID]; !ok {
		return fmt.Errorf("%w: %q", ErrUnknownServer, serverID)
	}
	return nil
}
