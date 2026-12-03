package extjobs

import (
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/manager"
	"github.com/pablopunk/nvm/native/internal/jobs"
)

// plan is the job one command gets, with the folder watches its triggers need. target names the installation whose
// command answer the plan came from, and what its runs need from it.
type plan struct {
	extensionID string
	command     api.Command
	target      manager.CommandTarget
	def         jobs.Definition
	watches     []fileWatch
}

// planFor returns the job for a command, or false when the command should not be a job. A command runs as a job when
// it declares a trigger the host runs for it (see triggerGate), or when it asks for a background or no-view mode (then it runs on demand from
// the Background Tasks list). A view command without triggers stays a palette command.
func planFor(answer manager.CommandResult, command api.Command, home string, gate triggerGate) (plan, bool) {
	extensionID := answer.ExtensionID
	id := jobIDFor(extensionID, command.ID)
	triggers, watches := mapTriggers(id, command.Triggers, home, gate)
	background := command.Mode == api.ModeBackground || command.Mode == api.ModeNoView
	if len(triggers) == 0 && !background {
		return plan{}, false
	}
	return plan{
		extensionID: extensionID,
		command:     command,
		target:      manager.CommandTarget{ExtensionID: extensionID, Origin: answer.Origin, Requires: gate.requiredBy(command.Triggers)},
		def: jobs.Definition{
			ID:       id,
			Title:    command.Title,
			Owner:    jobs.OwnerExtension,
			Scope:    extensionID,
			Triggers: triggers,
			Instance: answer.Origin,
		},
		watches: watches,
	}, true
}
