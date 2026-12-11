// Package scheduledprompts is the built-in that runs the user's prompts on a schedule: each prompt has a time of day and
// days, or a repeat, and every run asks the model, appends the answer to one note per prompt and posts a notification
// whose click opens the answer. The prompts are the extension's own data; the host keeps and runs their schedules
// through the Schedules service, so they run without the palette open.
//
// Layer: ext. The package imports api and the standard library.
package scheduledprompts

import (
	"errors"
	"fmt"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/search"
)

// ID is the built-in's identity.
const ID = "nevermind.scheduled-prompts"

// Command IDs. Open Result is what a notification click runs, with the prompt's id as its argument.
const (
	listCommandID = "list"
	openCommandID = "open-result"
)

// Action refs and the argument names they carry.
const (
	searchAction     = "search"
	pickAction       = "pick-schedule"
	pickSearchAction = "pick-search"
	saveAction       = "save"
	runAction        = "run"
	runNowAction     = "run-now"
	openAction       = "open"
	editAction       = "edit"
	saveTextAction   = "save-text"
	pauseActionID    = "pause"
	resumeAction     = "resume"
	deleteAction     = "delete"

	argID   = "id"
	argText = "text"
	argSpec = "spec"
)

// Extension is the Scheduled Prompts built-in. Its prompts live in its storage.
type Extension struct{}

// New returns the Scheduled Prompts built-in.
func New() Extension {
	return Extension{}
}

// Manifest identifies the built-in. It asks the model (ai), keeps answers in notes (notes), registers its schedules
// (jobs) and notifies (notify).
func (Extension) Manifest() api.Manifest {
	return api.Manifest{
		APIVersion: "1.0",
		Identity:   api.Identity{ID: ID, Title: viewTitle},
		Capabilities: []api.Capability{
			api.CapabilityAI, api.CapabilityNotes, api.CapabilityJobs, api.CapabilityNotify,
		},
	}
}

// Commands lists the page and Open Result, which a notification runs and a search can also find.
func (Extension) Commands(api.Context) ([]api.Command, error) {
	return []api.Command{
		{
			ID: listCommandID, Title: viewTitle, Subtitle: "Run a prompt every day, or every few hours", Icon: "alarm-clock",
			Keywords: []string{"schedule", "automation", "prompt", "recurring", "daily", "ai", "cron"},
			Section:  search.KindCommands, LearnKey: "cmd:" + viewTitle,
		},
		{
			ID: openCommandID, Title: "Open Scheduled Prompt Answer", Icon: "alarm-clock",
			Placement: []api.Placement{api.PlacementSearch},
			Keywords:  []string{"scheduled", "prompt", "answer", "result"},
			Arguments: []api.CommandArgument{{Name: argID}},
			Section:   search.KindCommands, LearnKey: "cmd:Open Scheduled Prompt Answer",
		},
	}, nil
}

// RunAction opens the page, answers its search, and creates, changes, runs and deletes prompts.
func (Extension) RunAction(ctx api.Context, in api.Invocation) (api.Result, error) {
	args := in.Ref.Args
	switch in.Ref.ID {
	case listCommandID:
		return showList(ctx, "", "")
	case searchAction:
		rows, err := promptRows(ctx, in.Value)
		return api.Result{Patch: &api.ViewPatch{Items: rows}}, err
	case openCommandID:
		return openResult(ctx, in.Launch.Arguments[argID])
	case openAction:
		return openResult(ctx, args[argID])
	case pickAction:
		view := pickerView(args[argID], args[argText], "")
		return ctx.Navigation().Push(&view), nil
	case pickSearchAction:
		return api.Result{Patch: &api.ViewPatch{Items: pickerView(args[argID], args[argText], in.Value).Items}}, nil
	case saveAction:
		return savePicked(ctx, args)
	case runAction:
		return api.Result{}, runPrompt(ctx, args[argID])
	case runNowAction:
		return runNow(ctx, args[argID])
	case editAction:
		return editText(ctx, args[argID])
	case saveTextAction:
		return saveText(ctx, args[argID], in.EditorContent)
	case pauseActionID, resumeAction:
		return setPaused(ctx, args[argID], in.Ref.ID == pauseActionID)
	case deleteAction:
		return remove(ctx, args[argID])
	}
	return api.Result{}, fmt.Errorf("the Scheduled Prompts built-in has no action %q: %w", in.Ref.ID, api.ErrInvalidInput)
}

// showList is the page with a toast, in the navigation mode the caller wants.
func showList(ctx api.Context, message string, mode api.NavigationMode) (api.Result, error) {
	view, err := listView(ctx, "")
	if err != nil {
		return api.Result{}, err
	}
	result := api.Result{View: &view, Navigation: mode}
	if message != "" {
		result.Toast = &api.Toast{Message: message}
	}
	return result, nil
}

// savePicked creates the prompt, or changes the schedule of the one named, from the chosen schedule.
func savePicked(ctx api.Context, args map[string]string) (api.Result, error) {
	trigger, ok := parseSpec(args[argSpec])
	if !ok {
		return api.Result{}, fmt.Errorf("%q is not a schedule: %w", args[argSpec], api.ErrInvalidInput)
	}
	prompt := Prompt{ID: newID(), Text: strings.TrimSpace(args[argText]), Triggers: []api.Trigger{trigger}}
	if id := args[argID]; id != "" {
		existing, found, err := promptByID(ctx, id)
		if err != nil || !found {
			return api.Result{}, errors.Join(err, errPromptGone)
		}
		prompt = existing
		prompt.Triggers = []api.Trigger{trigger}
	}
	if err := checkText(prompt.Text); err != nil {
		return api.Result{}, err
	}
	if err := savePrompt(ctx, prompt); err != nil {
		return api.Result{}, err
	}
	return api.Result{Navigation: api.NavPop, DataChanged: true, Toast: &api.Toast{Message: describe(prompt.Triggers)}}, nil
}

// checkText refuses an empty prompt and one past the size limit.
func checkText(text string) error {
	if text == "" || len(text) > maxPromptBytes {
		return fmt.Errorf("a prompt is between 1 and %d characters: %w", maxPromptBytes, api.ErrInvalidInput)
	}
	return nil
}

// runNow runs the prompt in the foreground of the page and says how it went.
func runNow(ctx api.Context, id string) (api.Result, error) {
	if err := runPrompt(ctx, id); err != nil {
		return api.Result{Toast: &api.Toast{Message: err.Error(), Tone: "error"}}, nil
	}
	return showList(ctx, "Answer added to its note", api.NavReplace)
}

// openResult shows the note of a prompt, or the page when the id names none.
func openResult(ctx api.Context, id string) (api.Result, error) {
	prompt, found, err := promptByID(ctx, id)
	if err != nil {
		return api.Result{}, err
	}
	if !found {
		return showList(ctx, "", "")
	}
	note, noted, err := noteOf(ctx, prompt)
	if err != nil {
		return api.Result{}, err
	}
	if !noted {
		return showList(ctx, "This prompt has no answers yet", "")
	}
	view := api.PreviewView(prompt.title(), note.Markdown)
	return api.Result{View: &view}, nil
}

// editText opens the prompt's text in an editor.
func editText(ctx api.Context, id string) (api.Result, error) {
	prompt, found, err := promptByID(ctx, id)
	if err != nil || !found {
		return api.Result{}, errors.Join(err, errPromptGone)
	}
	view := api.EditorView("Edit Prompt", prompt.Text, api.Run(saveTextAction, "Save", map[string]string{argID: id}))
	return ctx.Navigation().Push(&view), nil
}

// saveText stores the edited text, and registers the schedule again so its title follows.
func saveText(ctx api.Context, id, text string) (api.Result, error) {
	prompt, found, err := promptByID(ctx, id)
	if err != nil || !found {
		return api.Result{}, errors.Join(err, errPromptGone)
	}
	prompt.Text = strings.TrimSpace(text)
	if err := checkText(prompt.Text); err != nil {
		return api.Result{}, err
	}
	if err := savePrompt(ctx, prompt); err != nil {
		return api.Result{}, err
	}
	return api.Result{Navigation: api.NavPop, DataChanged: true}, nil
}

// setPaused pauses or resumes a prompt's schedule. A paused prompt keeps its text, note and schedule.
func setPaused(ctx api.Context, id string, paused bool) (api.Result, error) {
	prompt, found, err := promptByID(ctx, id)
	if err != nil || !found {
		return api.Result{}, errors.Join(err, errPromptGone)
	}
	prompt.Paused = paused
	if err := savePrompt(ctx, prompt); err != nil {
		return api.Result{}, err
	}
	if paused {
		return showList(ctx, "Paused", api.NavReplace)
	}
	return showList(ctx, "Resumed", api.NavReplace)
}

// remove deletes the prompt and its schedule. Its note stays.
func remove(ctx api.Context, id string) (api.Result, error) {
	if err := deletePrompt(ctx, id); err != nil {
		return api.Result{}, err
	}
	return showList(ctx, "Deleted", api.NavReplace)
}
