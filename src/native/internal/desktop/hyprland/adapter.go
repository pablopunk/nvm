package hyprland

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/pablopunk/nvm/native/internal/desktop"
	"github.com/pablopunk/nvm/native/internal/desktop/hyprland/hyprconfig"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// commandID names the command that removes or restores Nevermind's Hyprland config.
const commandID = "command:hyprland"

// Adapter is the Hyprland desktop integration.
type Adapter struct{ service *Service }

var _ desktop.Integration = Adapter{}

// NewAdapter is the integration over a service.
func NewAdapter(service *Service) Adapter { return Adapter{service: service} }

// Detect returns the adapter in a Hyprland session.
func Detect(host desktop.Host) (desktop.Integration, bool) {
	service := New(hyprconfig.Env{
		Getenv: host.Getenv, Home: host.Home, CompositorArgs: hyprconfig.CompositorArgs,
		Run: host.Run, UndoFile: filepath.Join(host.DataDir, "hyprland-undo.json"),
	}, filepath.Join(host.DataDir, "hyprland.json"), host.Now)
	if !service.Present() {
		return nil, false
	}
	return NewAdapter(service), true
}

// Name is Hyprland.
func (Adapter) Name() string { return "Hyprland" }

// Active is true, also after the user removed the config, since a command can bring it back.
func (Adapter) Active() bool { return true }

// Hotkeys binds through the portal only what the module does not run.
func (a Adapter) Hotkeys(system platform.Hotkeys, onChange func()) platform.Hotkeys {
	return a.service.Hotkeys(system, onChange)
}

// Sync keeps the module in line with the shortcuts.
func (a Adapter) Sync(ctx context.Context, desired desktop.Desired) (desktop.Outcome, error) {
	outcome, err := a.service.Sync(ctx, moduleFor(desired))
	return desktop.Outcome{OwnershipChanged: outcome.OwnershipChanged, Problem: problemOf(outcome)}, err
}

// problemOf names what a sync could not do, in a short sentence, or "" when all went well.
func problemOf(outcome SyncOutcome) string {
	switch {
	case len(outcome.Skipped) > 0:
		s := outcome.Skipped[0]
		return fmt.Sprintf("%s was not added: %s", s.What, s.Reason)
	case outcome.Result.Loaded == hyprconfig.LoadedMissing:
		return "Hyprland does not list the shortcuts after the reload; check the include in your config"
	}
	return ""
}

// UserBindRunsAction looks in the user's own Hyprland config.
func (a Adapter) UserBindRunsAction(ctx context.Context, actionID string) bool {
	return a.service.UserBindRunsAction(ctx, actionID)
}

// Commands offers the way out of the automatic config. The command removes the module and the one include line
// Nevermind added, and after that Nevermind leaves the config alone until the command restores it.
func (a Adapter) Commands() []desktop.Command {
	command := desktop.Command{
		ID: commandID, Icon: "monitor",
		Keywords: "hyprland compositor shortcuts keybinds window rules borders config remove undo uninstall",
		Title:    "Remove Hyprland Config", Subtitle: "Delete Nevermind's module and include from your Hyprland config",
		Run: a.removeConfig,
	}
	if a.service.State().Disabled {
		command.Title = "Set Up Hyprland Config"
		command.Subtitle = "Write Nevermind's shortcuts and window rule into your Hyprland config again"
		command.Run = a.restoreConfig
	}
	return []desktop.Command{command}
}

func (a Adapter) removeConfig(ctx context.Context) desktop.CommandResult {
	result := desktop.CommandResult{Message: "Removed Nevermind's Hyprland config", OwnershipChanged: true}
	if _, err := a.service.Remove(ctx); err != nil {
		result.Message = err.Error()
	}
	return result
}

func (a Adapter) restoreConfig(context.Context) desktop.CommandResult {
	if err := a.service.Enable(); err != nil {
		return desktop.CommandResult{Message: err.Error()}
	}
	return desktop.CommandResult{Message: "Setting up the Hyprland config", Sync: true}
}
