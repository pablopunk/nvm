package toolservers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

// ServerChangeKind is a change of one server the AI may propose besides add and edit.
type ServerChangeKind string

// The changes. Each one asks the user first and applies only to the entry its question showed.
const (
	ChangeEnable  ServerChangeKind = "enable"
	ChangeDisable ServerChangeKind = "disable"
	ChangeRemove  ServerChangeKind = "remove"
)

// ErrUnknownChange is a change kind the host does not make.
var ErrUnknownChange = errors.New("the change is enable, disable or remove")

// PreparedChange is one change the host described from its own data before the user is asked: the server, what it runs
// or reaches (its plan, when it can be computed) and, for enable, the PlanToken the question showed. It keeps the entry
// the question was built from; the change applies only while mcp.json still holds that entry.
type PreparedChange struct {
	ServerID string
	Kind     ServerChangeKind
	Plan     *LaunchPlan
	// Summary is the configured executable or host, for a server whose plan cannot be computed.
	Summary string
	Token   string
	entry   json.RawMessage
}

// PrepareChange describes a change of a configured server for the question, from one read of its entry. Enable needs
// a plan that can run, so the user approves turning on exactly that program or endpoint; disable and remove work on
// any listed server.
func (h *Host) PrepareChange(ctx context.Context, serverID string, kind ServerChangeKind) (PreparedChange, error) {
	if kind != ChangeEnable && kind != ChangeDisable && kind != ChangeRemove {
		return PreparedChange{}, ErrUnknownChange
	}
	entries, err := h.deps.File.serverEntries()
	if err != nil {
		return PreparedChange{}, err
	}
	entry, ok := entries[serverID]
	if !ok {
		return PreparedChange{}, fmt.Errorf("%w: %q", ErrUnknownServer, serverID)
	}
	server, err := parseServer(serverID, entry)
	if err != nil {
		return PreparedChange{}, err
	}
	change := PreparedChange{ServerID: serverID, Kind: kind, Summary: configSummary(server), entry: entry}
	plan, err := BuildLaunchPlan(ctx, h.deps.Programs, server)
	switch {
	case err == nil:
		change.Plan, change.Token = &plan, PlanToken(plan, server.Timeout)
	case kind == ChangeEnable:
		return PreparedChange{}, err
	}
	return change, nil
}

// ApplyChange makes a change the user allowed, inside the config transaction that checks the entry is still the one the
// question showed; otherwise it changes nothing (ErrPlanChanged). Enable also rechecks the program or endpoint, and
// approves nothing: a server that changed since approval still waits for the user's approval in MCP Servers.
func (h *Host) ApplyChange(ctx context.Context, change PreparedChange) error {
	switch change.Kind {
	case ChangeEnable:
		if _, err := h.planMatching(ctx, change.ServerID, change.Token); err != nil {
			return err
		}
		return h.setEnabledIfUnchanged(change, true)
	case ChangeDisable:
		return h.setEnabledIfUnchanged(change, false)
	case ChangeRemove:
		return h.removeServer(ctx, change.ServerID, change.entry)
	}
	return ErrUnknownChange
}

func (h *Host) setEnabledIfUnchanged(change PreparedChange, enabled bool) error {
	err := h.deps.File.Update(func(editor *ConfigEditor) error {
		if err := editor.requireEntry(change.ServerID, change.entry); err != nil {
			return err
		}
		if enabled {
			return editor.DeleteField(change.ServerID, "disabled")
		}
		return editor.SetField(change.ServerID, "disabled", true)
	})
	if err != nil {
		return err
	}
	if !enabled {
		h.Retire(change.ServerID)
	}
	h.ResetFailures(change.ServerID)
	return nil
}
