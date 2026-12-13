package scheduledprompts

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// systemInstructions tell the model it answers a task nobody watches, so the answer stands alone in a note.
const systemInstructions = "You run a task the user scheduled. They are not in the conversation: answer in " +
	"Markdown, complete and self-contained, without questions or offers to continue."

// notificationBodyRunes bounds the answer's preview in the notification.
const notificationBodyRunes = 200

// stampLayout is how a run's heading shows its time.
const stampLayout = "2006-01-02 15:04"

// errPromptGone is the failure of a run whose prompt the user deleted meanwhile.
var errPromptGone = errors.New("the prompt was deleted")

// runPrompt asks the model the prompt, appends the answer to the prompt's note, and notifies the user with a click that
// opens the answer. It is what a schedule runs and what Run Now runs.
func runPrompt(ctx api.Context, id string) error {
	prompt, found, err := promptByID(ctx, id)
	if err != nil {
		return err
	}
	if !found {
		return errPromptGone
	}
	reply, err := ctx.AI().Ask(prompt.Text, api.AIOptions{System: systemInstructions})
	if err != nil {
		recordRun(ctx, id, "", err)
		return err
	}
	note, err := appendAnswer(ctx, prompt, reply)
	if err != nil {
		recordRun(ctx, id, "", err)
		return err
	}
	recordRun(ctx, id, note.ID, nil)
	_ = notifyAnswer(ctx, prompt, reply)
	return nil
}

// recordRun stores how the last run went and the note that holds its answer, on the prompt as it is now, and refreshes
// the page when it is open, so its last run and answer show without reopening it.
func recordRun(ctx api.Context, id, noteID string, runErr error) {
	defer ctx.Views().Invalidate()
	prompt, found, err := promptByID(ctx, id)
	if err != nil || !found {
		return
	}
	prompt.LastRunAt = ctx.Clock().Now()
	prompt.LastError = ""
	if runErr != nil {
		prompt.LastError = runErr.Error()
	}
	if noteID != "" {
		prompt.NoteID = noteID
	}
	_ = storePrompts(ctx, prompt)
}

// appendAnswer adds the reply under a dated heading in the prompt's note, creating the note on the first run or when the
// user deleted it. A note saved by someone else meanwhile is appended to as it now stands.
func appendAnswer(ctx api.Context, prompt Prompt, reply string) (api.Note, error) {
	entry := "## " + ctx.Clock().Now().Local().Format(stampLayout) + "\n\n" + strings.TrimSpace(reply) + "\n"
	note, found, err := noteOf(ctx, prompt)
	if err != nil {
		return api.Note{}, err
	}
	if !found {
		return ctx.Notes().CreateWith("# " + prompt.title() + "\n\n" + entry)
	}
	updated, conflict, err := ctx.Notes().Update(note.ID, note.Markdown+"\n"+entry, note.UpdatedAt)
	if err != nil {
		return api.Note{}, err
	}
	if conflict {
		updated, conflict, err = ctx.Notes().Update(updated.ID, updated.Markdown+"\n"+entry, updated.UpdatedAt)
		if err == nil && conflict {
			err = errors.New("the note kept changing while the answer was saved")
		}
	}
	return updated, err
}

// noteOf is the prompt's note, and false when it has none yet or the user deleted it.
func noteOf(ctx api.Context, prompt Prompt) (api.Note, bool, error) {
	if prompt.NoteID == "" {
		return api.Note{}, false, nil
	}
	return ctx.Notes().Get(prompt.NoteID)
}

// notifyAnswer tells the user the answer is ready. Clicking the notification runs the Open Result command on the
// prompt's note. A refused notification is not a failed run: the answer is in the note.
func notifyAnswer(ctx api.Context, prompt Prompt, reply string) error {
	return ctx.System().NotifyWith(api.Notification{
		Title:  prompt.title(),
		Body:   preview(reply),
		Action: &api.NotificationAction{Command: openCommandID, Arguments: map[string]string{argID: prompt.ID}},
	})
}

// preview is the start of the reply on one line, short enough for a notification.
func preview(reply string) string {
	line := strings.Join(strings.Fields(reply), " ")
	runes := []rune(line)
	if len(runes) > notificationBodyRunes {
		return string(runes[:notificationBodyRunes-1]) + "…"
	}
	return line
}

// lastRunText says when the prompt last ran and how it went.
func lastRunText(prompt Prompt, now time.Time) string {
	switch {
	case prompt.LastError != "":
		return "Failed: " + prompt.LastError
	case prompt.LastRunAt.IsZero():
		return "Not run yet"
	}
	return fmt.Sprintf("Ran %s", relative(now.Sub(prompt.LastRunAt)))
}

// relative is a coarse age: "just now", "3 hours ago".
func relative(age time.Duration) string {
	switch {
	case age < time.Minute:
		return "just now"
	case age < time.Hour:
		return fmt.Sprintf("%d min ago", int(age.Minutes()))
	case age < 48*time.Hour:
		return fmt.Sprintf("%d h ago", int(age.Hours()))
	}
	return fmt.Sprintf("%d days ago", int(age.Hours()/24))
}
