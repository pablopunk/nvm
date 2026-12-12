package scheduledprompts

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// storageKey is the key the prompts are kept under in the extension's storage.
const storageKey = "prompts"

// maxPromptBytes bounds a prompt, so one cannot fill the model's context or the storage file.
const maxPromptBytes = 4000

// Prompt is one scheduled prompt: what to ask, when, and where its answers go. Its answers append to one note.
type Prompt struct {
	ID       string        `json:"id"`
	Text     string        `json:"text"`
	Triggers []api.Trigger `json:"triggers"`
	Paused   bool          `json:"paused,omitempty"`
	// NoteID is the note the answers append to, set by the first run.
	NoteID    string    `json:"noteId,omitempty"`
	LastRunAt time.Time `json:"lastRunAt,omitempty"`
	LastError string    `json:"lastError,omitempty"`
}

// title is the first line of the prompt, short enough for a row and a notification.
func (p Prompt) title() string {
	line, _, _ := strings.Cut(strings.TrimSpace(p.Text), "\n")
	runes := []rune(line)
	if len(runes) > 60 {
		return string(runes[:59]) + "…"
	}
	return line
}

// schedule is the prompt as the host's Schedules service takes it.
func (p Prompt) schedule() api.Schedule {
	return api.Schedule{
		Title:    "Prompt: " + p.title(),
		Triggers: p.Triggers,
		Run:      api.ActionRef{ID: runAction, Args: map[string]string{argID: p.ID}},
		Paused:   p.Paused,
	}
}

func newID() string {
	raw := make([]byte, 6)
	_, _ = rand.Read(raw)
	return hex.EncodeToString(raw)
}

// loadPrompts reads the stored prompts, oldest first.
func loadPrompts(ctx api.Context) ([]Prompt, error) {
	var prompts []Prompt
	if _, err := ctx.Storage().Get(storageKey, &prompts); err != nil {
		return nil, err
	}
	return prompts, nil
}

// promptByID finds one prompt among the stored ones.
func promptByID(ctx api.Context, id string) (Prompt, bool, error) {
	prompts, err := loadPrompts(ctx)
	if err != nil {
		return Prompt{}, false, err
	}
	for _, prompt := range prompts {
		if prompt.ID == id {
			return prompt, true, nil
		}
	}
	return Prompt{}, false, nil
}

// savePrompt stores prompt, replacing the one with its ID or adding it last, and registers its schedule with the host.
func savePrompt(ctx api.Context, prompt Prompt) error {
	prompts, err := loadPrompts(ctx)
	if err != nil {
		return err
	}
	replaced := false
	for index := range prompts {
		if prompts[index].ID == prompt.ID {
			prompts[index], replaced = prompt, true
		}
	}
	if !replaced {
		prompts = append(prompts, prompt)
	}
	if err := ctx.Schedules().Set(prompt.ID, prompt.schedule()); err != nil {
		return err
	}
	return ctx.Storage().Set(storageKey, prompts)
}

// storePrompts writes prompt to storage without touching its schedule, for what a run records.
func storePrompts(ctx api.Context, prompt Prompt) error {
	prompts, err := loadPrompts(ctx)
	if err != nil {
		return err
	}
	for index := range prompts {
		if prompts[index].ID == prompt.ID {
			prompts[index] = prompt
			return ctx.Storage().Set(storageKey, prompts)
		}
	}
	return nil
}

// deletePrompt removes the prompt and its schedule. Its note stays: the answers are the user's.
func deletePrompt(ctx api.Context, id string) error {
	prompts, err := loadPrompts(ctx)
	if err != nil {
		return err
	}
	kept := prompts[:0]
	for _, prompt := range prompts {
		if prompt.ID != id {
			kept = append(kept, prompt)
		}
	}
	if _, err := ctx.Schedules().Remove(id); err != nil {
		return err
	}
	return ctx.Storage().Set(storageKey, kept)
}
