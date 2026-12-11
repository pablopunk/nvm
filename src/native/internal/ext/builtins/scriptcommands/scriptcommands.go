// Package scriptcommands is the built-in that turns scripts into palette commands. A script declares its title, mode,
// icon, package and up to three arguments in comment lines, in Raycast's script command format (@raycast.* keys, with
// @nevermind.* aliases). The built-in scans ~/.config/nevermind/scripts and the folders its setting lists, lists one
// command per script, collects arguments in palette input rows, runs the script through the shell service with a
// timeout, and shows the output as its mode says: a preview, a toast with the last line, nothing, or an inline
// subtitle that a background interval refreshes. A change in the folders is noticed by a files.changed trigger.
//
// Layer: ext. The package imports api, search and the standard library.
package scriptcommands

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/search"
)

// ID is the built-in's identity.
const ID = "nevermind.script-commands"

// Ids of the built-in's own commands and actions. A script's command id is scriptID of its path.
const (
	CreateCommandID   = "create-script"
	AddDirCommandID   = "add-script-directory"
	changedCommandID  = "scripts-changed"
	createAction      = "create"
	saveAction        = "save"
	addDirAction      = "add-directory"
	collectedArg      = "collected"
	pathArg           = "path"
	changedDebounceMs = 500
)

// Extension is the script commands built-in. It keeps no state: the scripts are on disk and the inline lines are in
// the extension's storage.
type Extension struct{}

// New returns the script commands built-in.
func New() Extension {
	return Extension{}
}

// Manifest identifies the built-in. It reads and writes script files, runs them, and writes its folders setting.
func (Extension) Manifest() api.Manifest {
	empty, _ := json.Marshal("")
	return api.Manifest{
		APIVersion:   "1.0",
		Identity:     api.Identity{ID: ID, Title: "Script Commands"},
		Capabilities: []api.Capability{api.CapabilityShell, api.CapabilityDesktopFiles, api.CapabilitySettingsWrite},
		Settings: []api.SettingDefinition{{
			ID: DirectoriesSettingID, Title: "Script Folders", Type: api.SettingString, Value: empty,
			Description: "More folders to scan for script commands, separated by commas. " + DefaultDirectory + " is always scanned.",
		}},
	}
}

// Commands lists a command per script, the two commands that manage scripts, and the hidden job that notices changes
// in the scanned folders.
func (Extension) Commands(ctx api.Context) ([]api.Command, error) {
	roots := directories(ctx)
	commands := []api.Command{createCommand(), addDirectoryCommand(), changedCommand(roots)}
	for _, script := range scan(ctx, roots) {
		commands = append(commands, commandOf(ctx, script))
	}
	return commands, nil
}

// createCommand is Create Script Command.
func createCommand() api.Command {
	return api.Command{
		ID: CreateCommandID, Title: "Create Script Command", Subtitle: "Write a script and edit it", Icon: "file-plus",
		Keywords: []string{"script", "raycast", "shell", "new"}, Section: search.KindCommands, LearnKey: "cmd:Create Script Command",
		Placement: []api.Placement{api.PlacementSearch},
	}
}

// addDirectoryCommand is Add Script Folder, which lists one more folder in the setting.
func addDirectoryCommand() api.Command {
	return api.Command{
		ID: AddDirCommandID, Title: "Add Script Folder", Subtitle: "Scan another folder for script commands", Icon: "folder-plus",
		Keywords: []string{"script", "folder", "directory"}, Section: search.KindCommands, LearnKey: "cmd:Add Script Folder",
		Placement: []api.Placement{api.PlacementSearch},
	}
}

// changedCommand is the hidden job that runs when a scanned folder changes, so the command list follows the files.
func changedCommand(roots []string) api.Command {
	none := false
	return api.Command{
		ID: changedCommandID, Title: "Refresh Script Commands", Mode: api.ModeBackground,
		Placement: []api.Placement{api.PlacementHidden}, Customizable: &none,
		Triggers: []api.Trigger{{Type: api.TriggerFilesChanged, Roots: roots, DebounceMs: changedDebounceMs}},
	}
}

// commandOf is the command of one script. A script that prints in a view, or asks for arguments, opens the palette; the
// others run in place. An inline script refreshes itself on its interval.
func commandOf(ctx api.Context, script Script) api.Command {
	header := script.Header
	command := api.Command{
		ID: script.ID, Title: header.Title, Subtitle: subtitleOf(ctx, script), Icon: iconOf(header.Icon),
		Keywords: keywordsOf(header), Mode: api.ModeView, Section: search.KindCommands, LearnKey: "cmd:" + header.Title,
		Placement: []api.Placement{api.PlacementSearch}, Arguments: declaredArguments(header.Arguments),
	}
	if header.Mode != ModeFullOutput && len(header.Arguments) == 0 {
		command.Mode = api.ModeNoView
	}
	if header.Mode == ModeInline && header.Refresh > 0 {
		command.Triggers = []api.Trigger{{Type: api.TriggerInterval, Every: header.Refresh.String()}}
	}
	return command
}

// keywordsOf are the words that find a script besides its title: the script word and its package.
func keywordsOf(header Header) []string {
	if header.PackageName == "" {
		return []string{"script"}
	}
	return []string{"script", header.PackageName}
}

// subtitleOf is the inline script's last line, else its description or package name.
func subtitleOf(ctx api.Context, script Script) string {
	if script.Header.Mode == ModeInline {
		var line string
		if found, _ := ctx.Storage().Get(inlineKey(script.ID), &line); found && line != "" {
			return line
		}
	}
	if script.Header.Description != "" {
		return script.Header.Description
	}
	return script.Header.PackageName
}

// iconOf is the header's icon when it names a Lucide icon, else the terminal. Emoji and file icons are not drawn by a
// command row.
func iconOf(icon string) string {
	if icon != "" && strings.Trim(icon, "abcdefghijklmnopqrstuvwxyz0123456789-") == "" {
		return icon
	}
	return "terminal"
}

// declaredArguments are the command line arguments a script's header declares, as argument1 to argument3.
func declaredArguments(arguments []Argument) []api.CommandArgument {
	var declared []api.CommandArgument
	for i, argument := range arguments {
		declared = append(declared, api.CommandArgument{Name: argumentName(i), Type: api.ArgumentString, Required: !argument.Optional})
	}
	return declared
}

// RunAction runs a script, creates one, saves one, or adds a folder.
func (Extension) RunAction(ctx api.Context, in api.Invocation) (api.Result, error) {
	switch in.Ref.ID {
	case CreateCommandID:
		return promptForTitle(ctx), nil
	case createAction:
		return createScript(ctx, in.Form["title"].Text)
	case saveAction:
		return saveScript(ctx, in.Ref.Args[pathArg], in.EditorContent)
	case AddDirCommandID:
		return promptForFolder(ctx), nil
	case addDirAction:
		return addDirectory(ctx, in.Form["folder"].Text)
	case changedCommandID:
		ctx.Views().InvalidateRoot()
		return api.Result{}, nil
	}
	return runScript(ctx, in)
}

// runScript runs the script the command id names, asking for its arguments first when the run has none.
func runScript(ctx api.Context, in api.Invocation) (api.Result, error) {
	script, found := scriptByID(ctx, in.Ref.ID)
	if !found {
		return api.Result{}, fmt.Errorf("script %q is gone: %w", in.Ref.ID, api.ErrNotFound)
	}
	if needsPrompt(script, in) {
		next := promptForArguments(ctx, script)
		return api.Result{Next: &next}, nil
	}
	out, err := execute(ctx, script, argumentValues(script, in))
	if err != nil {
		return failureToast(script, err), nil
	}
	return resultFor(ctx, script, out), nil
}

// promptForArguments asks for the script's arguments one palette input at a time, then runs it again with the answers.
func promptForArguments(ctx api.Context, script Script) api.Action {
	fields := make([]api.Field, len(script.Header.Arguments))
	for i, argument := range script.Header.Arguments {
		fields[i] = fieldOf(i, argument)
	}
	run := api.Run(script.ID, script.Header.Title, map[string]string{collectedArg: "1"})
	run.DismissAfterRun = script.Header.Mode != ModeFullOutput
	return ctx.Input().Prompt(api.PromptSpec{Title: script.Header.Title, Fields: fields, Action: run, SubmitTitle: "Run"})
}

// fieldOf is the palette input of one argument.
func fieldOf(index int, argument Argument) api.Field {
	field := api.Field{ID: argumentName(index), Label: argument.Placeholder, Placeholder: argument.Placeholder, Required: !argument.Optional, Type: api.FieldText}
	if field.Label == "" {
		field.Label = fmt.Sprintf("Argument %d", index+1)
	}
	switch argument.Kind {
	case ArgPassword:
		field.Type = api.FieldPassword
	case ArgDropdown:
		field.Type = api.FieldSelect
		for _, choice := range argument.Choices {
			field.Options = append(field.Options, api.Option{Title: choice.Title, Value: choice.Value})
		}
	}
	return field
}

var _ api.CommandProvider = Extension{}
