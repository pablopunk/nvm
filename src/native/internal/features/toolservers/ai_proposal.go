package toolservers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ImportAIProposal is a server the built-in AI proposed to add or edit. It is previewed and saved as an import: the
// host computes the plan the user sees, and only the user's Save of that held preview writes mcp.json and approves it.
const ImportAIProposal ImportSource = "ai"

// Refusals of an AI proposal. Each one holds no preview and writes nothing.
var (
	ErrProposalInvalidID       = errors.New("an MCP server id is 1 to 24 lower-case letters, digits and dashes")
	ErrProposalIDTaken         = errors.New("an MCP server with that id exists; propose an edit of it instead")
	ErrProposalTransport       = errors.New("propose either a command (with args, cwd and env) or a URL (with headers)")
	ErrProposalCredentialValue = errors.New("a credential value never passes through the AI: write ${secret:<slot>} " +
		"in its place, and the user sets the value in MCP Servers")
)

// ProposedServer is what the AI may propose for one server: a local program or a remote URL. Env and header values
// are literal non-secret values or ${secret:<slot>} and ${env:NAME} references; a credential value is refused.
type ProposedServer struct {
	ID             string
	Command        string
	Args           []string
	Cwd            string
	Env            map[string]string
	URL            string
	Headers        map[string]string
	TimeoutSeconds float64
}

// proposalFieldNames are the entry fields a proposal sets. An edit replaces all of them, in every spelling, and keeps
// every other field of the entry (disabled, alwaysAllow and keys Nevermind does not know).
var proposalFieldNames = []string{"type", "transport", "command", "args", "cwd", "env", "url", "headers", "timeout"}

// PreviewProposal computes what saving the AI's proposal would do and holds it like an import preview, under a token
// that only the user's Save presents back. A proposal that carries anything credential-like is refused (see
// checkProposalCredentials). An add needs a free id; an edit names an existing server and records the
// entry it replaces, so a save refuses when someone changed that entry since. Nothing is written.
func (h *Host) PreviewProposal(ctx context.Context, proposal ProposedServer, edit bool) (string, ImportPreview, error) {
	if proposal.ID == "" || SlugServerID(proposal.ID) != proposal.ID {
		return "", ImportPreview{}, ErrProposalInvalidID
	}
	if err := checkProposalCredentials(proposal); err != nil {
		return "", ImportPreview{}, err
	}
	entries, err := h.deps.File.serverEntries()
	if err != nil {
		return "", ImportPreview{}, err
	}
	base, exists := entries[proposal.ID]
	switch {
	case edit && !exists:
		return "", ImportPreview{}, fmt.Errorf("%w: %q", ErrUnknownServer, proposal.ID)
	case !edit && exists:
		return "", ImportPreview{}, fmt.Errorf("%w: %q", ErrProposalIDTaken, proposal.ID)
	}
	entry, err := proposedEntry(base, proposal)
	if err != nil {
		return "", ImportPreview{}, err
	}
	server, err := previewProposedServer(ctx, h, proposal.ID, entry, base)
	if err != nil {
		return "", ImportPreview{}, err
	}
	preview := ImportPreview{Source: ImportAIProposal, Servers: []ImportedServer{server}, nonce: randomSuffix()[:6]}
	token, err := h.holdPreview(preview)
	if err != nil {
		return "", ImportPreview{}, err
	}
	return token, preview, nil
}

// previewProposedServer is the proposal's one preview row. Unlike an import, a literal credential is refused rather
// than moved, and a server that cannot run is refused rather than listed.
func previewProposedServer(ctx context.Context, h *Host, id string, entry, replaces json.RawMessage) (ImportedServer, error) {
	if _, moved, err := moveLiteralSecrets(entry, "check"); err != nil {
		return ImportedServer{}, fmt.Errorf("%w: %v", ErrInvalidConfig, err)
	} else if len(moved) > 0 {
		return ImportedServer{}, ErrProposalCredentialValue
	}
	config, err := parseServer(id, entry)
	if err != nil {
		return ImportedServer{}, err
	}
	if config.Unavailable != "" {
		return ImportedServer{}, fmt.Errorf("%w: %s", ErrServerUnavailable, config.Unavailable)
	}
	plan, err := BuildLaunchPlan(ctx, h.deps.Programs, config)
	if err != nil {
		return ImportedServer{}, err
	}
	return ImportedServer{
		SourceKey: id, ID: id, Config: config, Plan: &plan, NeedsValues: referencesWithoutMovedValues(plan, nil),
		ProposedGrants: config.ProposedGrants, entry: entry, replaces: replaces,
	}, nil
}

// proposedEntry is the mcp.json entry of a proposal: the fields it sets over what else the replaced entry holds.
func proposedEntry(base json.RawMessage, proposal ProposedServer) (json.RawMessage, error) {
	fields := map[string]json.RawMessage{}
	if base != nil {
		if err := json.Unmarshal(base, &fields); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidConfig, err)
		}
		dropProposalFields(fields)
	}
	set := func(key string, value any) {
		fields[key], _ = json.Marshal(value)
	}
	switch {
	case proposal.Command != "" && proposal.URL == "" && len(proposal.Headers) == 0:
		set("command", proposal.Command)
		setWhenAny(set, "args", proposal.Args, len(proposal.Args))
		setWhenAny(set, "cwd", proposal.Cwd, len(proposal.Cwd))
		setWhenAny(set, "env", proposal.Env, len(proposal.Env))
	case proposal.URL != "" && proposal.Command == "" && len(proposal.Args)+len(proposal.Env)+len(proposal.Cwd) == 0:
		set("type", string(TransportHTTP))
		set("url", proposal.URL)
		setWhenAny(set, "headers", proposal.Headers, len(proposal.Headers))
	default:
		return nil, ErrProposalTransport
	}
	if proposal.TimeoutSeconds > 0 {
		set("timeout", proposal.TimeoutSeconds)
	}
	return json.Marshal(fields)
}

func setWhenAny(set func(string, any), key string, value any, size int) {
	if size > 0 {
		set(key, value)
	}
}

func dropProposalFields(fields map[string]json.RawMessage) {
	for key := range fields {
		for _, name := range proposalFieldNames {
			if strings.EqualFold(key, name) {
				delete(fields, key)
			}
		}
	}
}
