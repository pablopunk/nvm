package scriptcommands

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// maxNameAttempts is how many names a new script tries before it gives up on finding a free one.
const maxNameAttempts = 50

// makeDefaultFolder creates the default scripts folder. The files service never creates folders, so the shell does.
const makeDefaultFolder = `mkdir -p "$HOME/.config/nevermind/scripts"`

var unsafeNameRunes = regexp.MustCompile(`[^a-z0-9]+`)

// promptForTitle asks for the new script's title in the palette input.
func promptForTitle(ctx api.Context) api.Result {
	prompt := ctx.Input().Prompt(api.PromptSpec{
		Title: "Create Script Command", SubmitTitle: "Create",
		Fields: []api.Field{{ID: "title", Label: "Title", Type: api.FieldText, Required: true, Placeholder: "What the command is called"}},
		Action: api.Run(createAction, "Create", nil),
	})
	return api.Result{Next: &prompt}
}

// template is a new script: Raycast's metadata comments over a shell body that prints one line.
func template(title string) string {
	return fmt.Sprintf(`#!/bin/bash

# Required parameters:
# @raycast.schemaVersion 1
# @raycast.title %s
# @raycast.mode compact

# Optional parameters:
# @raycast.icon terminal
# @raycast.packageName Scripts
# @raycast.argument1 { "type": "text", "placeholder": "Name", "optional": true }

echo "Hello ${1:-world}"
`, title)
}

// fileName is the script's file name for a title: lowercase words joined by dashes.
func fileName(title string) string {
	name := strings.Trim(unsafeNameRunes.ReplaceAllString(strings.ToLower(title), "-"), "-")
	if name == "" {
		name = "script"
	}
	return name
}

// createScript writes a new executable script from the template into the default folder and opens it in the editor.
func createScript(ctx api.Context, title string) (api.Result, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return api.Result{}, fmt.Errorf("a script needs a title: %w", api.ErrInvalidInput)
	}
	shell := ctx.Desktop().Shell()
	if _, err := shell.Script(makeDefaultFolder, api.ShellOptions{}); err != nil {
		return api.Result{}, fmt.Errorf("the scripts folder could not be created: %w", err)
	}
	content := template(title)
	ref, err := writeFresh(ctx, fileName(title), content)
	if err != nil {
		return api.Result{}, err
	}
	if _, err := shell.Exec("chmod", []string{"+x", ref.Path}, api.ShellOptions{}); err != nil {
		return api.Result{}, fmt.Errorf("the script could not be made executable: %w", err)
	}
	ctx.Views().InvalidateRoot()
	view := api.EditorView(title, content, api.Run(saveAction, "Save", map[string]string{pathArg: ref.Path}))
	return api.Result{View: &view, Toast: &api.Toast{Message: "Created " + ref.Name, Tone: string(api.ToneSuccess)}}, nil
}

// writeFresh writes content to the first free name in the default folder: name.sh, then name-2.sh and so on.
func writeFresh(ctx api.Context, name, content string) (api.FileRef, error) {
	files := ctx.Desktop().Files()
	for attempt := 1; attempt <= maxNameAttempts; attempt++ {
		candidate := name
		if attempt > 1 {
			candidate += "-" + strconv.Itoa(attempt)
		}
		path := DefaultDirectory + "/" + candidate + ".sh"
		ref, err := files.WriteText(path, content, false)
		if err == nil {
			return ref, nil
		}
		if _, statErr := files.Metadata(path); statErr != nil {
			return api.FileRef{}, fmt.Errorf("the script could not be written: %w", err)
		}
	}
	return api.FileRef{}, fmt.Errorf("no free script name for %q", name)
}

// saveScript writes the editor's text back over the script.
func saveScript(ctx api.Context, path, content string) (api.Result, error) {
	if path == "" {
		return api.Result{}, fmt.Errorf("no script to save: %w", api.ErrInvalidInput)
	}
	if _, err := ctx.Desktop().Files().WriteText(path, content, true); err != nil {
		return api.Result{}, err
	}
	ctx.Views().InvalidateRoot()
	return api.Result{Toast: &api.Toast{Message: "Script saved", Tone: string(api.ToneSuccess)}}, nil
}

// promptForFolder asks for another folder to scan with the native folder picker.
func promptForFolder(ctx api.Context) api.Result {
	prompt := ctx.Input().Prompt(api.PromptSpec{
		Title: "Add Script Folder", SubmitTitle: "Add",
		Fields: []api.Field{{ID: "folder", Label: "Folder", Type: api.FieldFolder, Required: true, ButtonLabel: "Scan Folder"}},
		Action: api.Run(addDirAction, "Add", nil),
	})
	return api.Result{Next: &prompt}
}

// addDirectory lists one more folder in the setting, once.
func addDirectory(ctx api.Context, folder string) (api.Result, error) {
	folder = strings.TrimSpace(folder)
	if folder == "" || strings.Contains(folder, ",") {
		return api.Result{}, fmt.Errorf("a folder without a comma is needed: %w", api.ErrInvalidInput)
	}
	var listed string
	_ = ctx.Settings().Get(DirectoriesSettingID, &listed)
	roots := splitDirectories(listed)
	if contains(roots, folder) {
		return api.Result{Toast: &api.Toast{Message: "Already scanned"}}, nil
	}
	if err := ctx.Settings().Set(DirectoriesSettingID, strings.Join(append(roots[1:], folder), ",")); err != nil {
		return api.Result{}, err
	}
	ctx.Views().InvalidateRoot()
	return api.Result{Toast: &api.Toast{Message: "Scanning " + folder, Tone: string(api.ToneSuccess)}}, nil
}
