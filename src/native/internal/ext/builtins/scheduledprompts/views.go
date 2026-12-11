package scheduledprompts

import (
	"strings"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

const (
	viewTitle   = "Scheduled Prompts"
	placeholder = "Type a prompt to schedule, or search your prompts"
	pickerTitle = "Choose a schedule"
	pickerHint  = "Type a time like “weekdays 18:00” or “every 2h”"
)

// presets are the schedules the picker always offers, in the words the picker also reads.
var presets = []string{"daily 08:30", "weekdays 08:30", "weekdays 18:00", "every 1h", "every 2h", "mon 09:00"}

// listView is the page: the user's prompts, and a row that creates a prompt from what the search field holds.
func listView(ctx api.Context, query string) (api.View, error) {
	rows, err := promptRows(ctx, query)
	if err != nil {
		return api.View{}, err
	}
	view := api.ListView(viewTitle, rows...)
	view.Placeholder = placeholder
	view.Search = &api.ActionRef{ID: searchAction}
	view.EmptyView = &api.EmptyState{Title: "No scheduled prompts", Subtitle: "Type a prompt, then choose when it runs."}
	return view, nil
}

// promptRows is the create row for a typed prompt followed by the prompts that match it.
func promptRows(ctx api.Context, query string) ([]api.Item, error) {
	query = strings.TrimSpace(query)
	var rows []api.Item
	if query != "" {
		create := api.Run(pickAction, "Choose Schedule", map[string]string{argText: query})
		rows = append(rows, api.Item{
			ID: "new", Title: "Schedule “" + query + "”", Subtitle: "Choose when it runs", Icon: "plus",
			Primary: api.Primary(create),
		})
	}
	prompts, err := loadPrompts(ctx)
	if err != nil {
		return nil, err
	}
	now := ctx.Clock().Now()
	for _, prompt := range prompts {
		if query == "" || strings.Contains(strings.ToLower(prompt.Text), strings.ToLower(query)) {
			rows = append(rows, promptRow(prompt, now))
		}
	}
	return rows, nil
}

// promptRow is one prompt: its schedule and last run, with the actions that change it. Enter shows the latest answer, or
// runs the prompt when it has none.
func promptRow(prompt Prompt, now time.Time) api.Item {
	args := map[string]string{argID: prompt.ID}
	run := api.Run(runNowAction, "Run Now", args)
	open := api.Run(openAction, "Show Answers", args)
	primary := run
	actions := []api.Action{run}
	if prompt.NoteID != "" {
		primary = open
		actions = []api.Action{open, run}
	}
	actions = append(actions,
		api.Run(editAction, "Edit Prompt", args),
		api.Run(pickAction, "Change Schedule", map[string]string{argID: prompt.ID, argText: prompt.Text}),
		pauseAction(prompt),
		api.Run(deleteAction, "Delete Prompt", args),
	)
	subtitle := describe(prompt.Triggers) + " · " + lastRunText(prompt, now)
	icon := "alarm-clock"
	if prompt.Paused {
		subtitle, icon = "Paused · "+subtitle, "pause"
	}
	return api.Item{
		ID: prompt.ID, Title: prompt.title(), Subtitle: subtitle, Icon: icon,
		Primary: api.Primary(primary), Actions: actions,
	}
}

func pauseAction(prompt Prompt) api.Action {
	args := map[string]string{argID: prompt.ID}
	if prompt.Paused {
		return api.Run(resumeAction, "Resume", args)
	}
	return api.Run(pauseActionID, "Pause", args)
}

// pickerView lists the schedules to choose from for a prompt: the one the search field reads as a schedule, then the
// presets. id is empty while a new prompt is being made.
func pickerView(id, text, query string) api.View {
	var rows []api.Item
	if trigger, ok := parseSpec(query); ok {
		rows = append(rows, scheduleRow(id, text, query, trigger))
	}
	for _, preset := range presets {
		if trigger, ok := parseSpec(preset); ok {
			rows = append(rows, scheduleRow(id, text, preset, trigger))
		}
	}
	view := api.ListView(pickerTitle, rows...)
	view.Placeholder = pickerHint
	view.Search = &api.ActionRef{ID: pickSearchAction, Args: map[string]string{argID: id, argText: text}}
	return view
}

// scheduleRow is one schedule choice; Enter saves the prompt with it.
func scheduleRow(id, text, spec string, trigger api.Trigger) api.Item {
	save := api.Run(saveAction, "Save", map[string]string{argID: id, argText: text, argSpec: spec})
	return api.Item{ID: "spec:" + spec, Title: describe([]api.Trigger{trigger}), Icon: "clock", Primary: api.Primary(save)}
}
