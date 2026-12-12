package manager

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/ext/supervisor"
	"github.com/pablopunk/nvm/native/internal/search"
)

// CommandResult is one running extension's durable commands. Failure is set as for SearchResult.
type CommandResult struct {
	ExtensionID string
	Origin      any `json:"-"`
	Title       string
	Commands    []api.Command
	// Capabilities are the extension's declared capabilities, so triggers that report desktop data can require them.
	Capabilities []api.Capability
	Failure      *api.Failure
	// Pending marks an enabled extension whose runtime is starting, for the first time or after a reload. It has no
	// answer yet, so Commands is empty and callers keep what they knew of its commands.
	Pending bool
}

// Commands asks every running extension for its durable commands and waits for each, within the Commands budget. The
// palette lists CachedCommands instead, so it never waits on a child.
func (m *Manager) Commands(ctx context.Context) []CommandResult {
	return m.commandsWithin(ctx, m.config.BudgetFor(protocol.MethodCommands))
}

// HasRunAction reports whether an enabled extension currently declares the action entry point used by palette commands.
func (m *Manager) HasRunAction(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, err := m.findLocked(id)
	if err != nil || !m.isRunnable(e) || e.runtime == nil {
		return false
	}
	return offersMethod(e.runtime.Offers(protocol.MethodRun))
}

// commandDeclared reports whether the last commands the extension answered include commandID, and whether they are
// known: an extension that has not answered yet, or answered with a failure, has no known commands.
func (m *Manager) commandDeclared(extensionID, commandID string) (declared, known bool) {
	result, ok := m.commands.lookup(extensionID)
	if !ok || result.Pending || result.Failure != nil {
		return false, false
	}
	return slices.ContainsFunc(result.Commands, func(command api.Command) bool { return command.ID == commandID }), true
}

func (m *Manager) commandsWithin(ctx context.Context, budget supervisor.Budget) []CommandResult {
	targets, pending := m.commandTargets()
	results := make([]CommandResult, 0, len(targets)+len(pending))
	for _, target := range targets {
		if known, ok := m.commands.lookup(target.id); ok && isDormant(target) {
			results = append(results, known)
			continue
		}
		result := m.commandsOf(ctx, target, budget)
		if generation, ok := m.commands.begin(target.id, m.config.Clock.Now()); ok {
			m.rememberCommands(target, generation, result)
		}
		results = append(results, result)
	}
	return append(results, pending...)
}

// commandTargets takes one snapshot, under the lock and reading each runtime's status and methods once, of the runtimes to ask
// for their commands and of the enabled extensions that cannot answer yet because they are starting or reloading. A
// runtime that changes state meanwhile is in exactly one of the two, never in neither.
func (m *Manager) commandTargets() ([]runtimeTarget, []CommandResult) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var targets []runtimeTarget
	var pending []CommandResult
	for _, key := range m.sortedKeysLocked() {
		e := m.entries[key]
		if e.runtime == nil || !m.isRunnable(e) {
			continue
		}
		status, provides := e.runtime.Offers(protocol.MethodCommands)
		switch {
		case !isAnswerable(status):
			pending = append(pending, CommandResult{ExtensionID: e.bundle.Manifest.ID, Title: e.bundle.Manifest.Title, Origin: snapshotIdentityLocked(e), Pending: true})
		case offersMethod(status, provides):
			targets = append(targets, runtimeTargetOfLocked(e))
		}
	}
	return targets, pending
}

func (m *Manager) commandsOf(ctx context.Context, target runtimeTarget, budget supervisor.Budget) CommandResult {
	result := CommandResult{ExtensionID: target.id, Title: target.title, Origin: target.origin, Capabilities: target.capabilities}
	callCtx, cancel := m.callContext(ctx, target.id, budget)
	defer cancel()
	response, err := target.runtime.Call(callCtx, protocol.MethodCommands, "", nil)
	switch {
	case err != nil:
		result.Failure = failureOf(err)
	case response.Failure != nil:
		result.Failure = response.Failure
	default:
		if err := json.Unmarshal(response.Data, &result.Commands); err != nil {
			result.Failure = &api.Failure{Code: api.CodeInternal, Message: "commands are not valid"}
		}
		applyCommandTitles(result.Commands, target.commandTitles)
	}
	return result
}

// applyCommandTitles gives each command the title the manifest renames it to, when it has one.
func applyCommandTitles(commands []api.Command, titles map[string]string) {
	for i := range commands {
		if title, ok := titles[commands[i].ID]; ok {
			commands[i].Title = title
		}
	}
}

// CommandMatches reports whether a command answers the query: its title, one of its aliases or one of its keywords
// matches the query as a phrase, a substring or a word. The root search lists a command for every query it matches.
func CommandMatches(command api.Command, query string) bool {
	texts := slices.Concat([]string{command.Title}, command.Aliases, command.Keywords)
	for _, text := range texts {
		if search.Score(text, query) >= search.PhraseScoreFloor {
			return true
		}
	}
	return false
}
