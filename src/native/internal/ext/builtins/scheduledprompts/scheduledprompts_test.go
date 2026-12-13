package scheduledprompts

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

var testNow = time.Date(2026, 12, 11, 8, 30, 0, 0, time.UTC)

type fakeStorage struct {
	api.Storage
	values map[string]json.RawMessage
}

func (s *fakeStorage) Get(key string, into any) (bool, error) {
	raw, ok := s.values[key]
	if !ok {
		return false, nil
	}
	return true, json.Unmarshal(raw, into)
}

func (s *fakeStorage) Set(key string, value any) error {
	raw, err := json.Marshal(value)
	s.values[key] = raw
	return err
}

type fakeSchedules struct {
	api.Schedules
	held map[string]api.Schedule
}

func (s *fakeSchedules) Set(key string, schedule api.Schedule) error {
	s.held[key] = schedule
	return nil
}

func (s *fakeSchedules) Remove(key string) (bool, error) {
	_, ok := s.held[key]
	delete(s.held, key)
	return ok, nil
}

type fakeAI struct {
	api.AI
	prompts []string
	reply   string
	err     error
}

func (a *fakeAI) Ask(prompt string, _ api.AIOptions) (string, error) {
	a.prompts = append(a.prompts, prompt)
	return a.reply, a.err
}

type fakeNotes struct {
	api.Notes
	notes map[string]api.Note
	saved int
}

func (n *fakeNotes) CreateWith(markdown string) (api.Note, error) {
	note := api.Note{ID: "note-1", Markdown: markdown, UpdatedAt: testNow}
	n.notes[note.ID] = note
	return note, nil
}

func (n *fakeNotes) Get(id string) (api.Note, bool, error) {
	note, ok := n.notes[id]
	return note, ok, nil
}

func (n *fakeNotes) Update(id, markdown string, updatedAt time.Time) (api.Note, bool, error) {
	n.saved++
	note := n.notes[id]
	if !note.UpdatedAt.Equal(updatedAt) {
		return note, true, nil
	}
	note.Markdown, note.UpdatedAt = markdown, updatedAt.Add(time.Second)
	n.notes[id] = note
	return note, false, nil
}

type fakeSystem struct {
	api.System
	sent []api.Notification
}

func (s *fakeSystem) NotifyWith(notification api.Notification) error {
	s.sent = append(s.sent, notification)
	return nil
}

type fakeClock struct{}

func (fakeClock) Now() time.Time { return testNow }

type fakeContext struct {
	api.Context
	storage   *fakeStorage
	schedules *fakeSchedules
	ai        *fakeAI
	notes     *fakeNotes
	system    *fakeSystem
	views     *fakeViews
}

type fakeViews struct {
	api.Views
	invalidations int
}

func (v *fakeViews) Invalidate() { v.invalidations++ }

func newContext() fakeContext {
	return fakeContext{
		storage: &fakeStorage{values: map[string]json.RawMessage{}}, schedules: &fakeSchedules{held: map[string]api.Schedule{}},
		ai: &fakeAI{reply: "Rain at noon."}, notes: &fakeNotes{notes: map[string]api.Note{}}, system: &fakeSystem{}, views: &fakeViews{},
	}
}

func (c fakeContext) Storage() api.Storage     { return c.storage }
func (c fakeContext) Schedules() api.Schedules { return c.schedules }
func (c fakeContext) AI() api.AI               { return c.ai }
func (c fakeContext) Notes() api.Notes         { return c.notes }
func (c fakeContext) System() api.System       { return c.system }
func (c fakeContext) Clock() api.Clock         { return fakeClock{} }
func (c fakeContext) Views() api.Views         { return c.views }

func (c fakeContext) Navigation() api.Navigation { return fakeNavigation{} }

type fakeNavigation struct{ api.Navigation }

func (fakeNavigation) Push(view *api.View) api.Result {
	return api.Result{View: view, Navigation: api.NavPush}
}

func invoke(t *testing.T, ctx fakeContext, id string, args map[string]string) api.Result {
	t.Helper()
	result, err := New().RunAction(ctx, api.Invocation{Ref: api.ActionRef{ID: id, Args: args}})
	if err != nil {
		t.Fatalf("%s: %v", id, err)
	}
	return result
}

func createPrompt(t *testing.T, ctx fakeContext) Prompt {
	t.Helper()
	invoke(t, ctx, saveAction, map[string]string{argText: "Summarize the weather", argSpec: "weekdays 08:30"})
	prompts, err := loadPrompts(ctx)
	if err != nil || len(prompts) != 1 {
		t.Fatalf("prompts = %+v, %v", prompts, err)
	}
	return prompts[0]
}

func TestSavingAScheduleStoresThePromptAndRegistersItWithTheHost(t *testing.T) {
	ctx := newContext()
	prompt := createPrompt(t, ctx)
	schedule, ok := ctx.schedules.held[prompt.ID]
	if !ok {
		t.Fatal("the host holds no schedule for the prompt")
	}
	if schedule.Run.ID != runAction || schedule.Run.Args[argID] != prompt.ID || schedule.Paused {
		t.Fatalf("schedule = %+v", schedule)
	}
	if len(schedule.Triggers) != 1 || schedule.Triggers[0].At != "08:30" || len(schedule.Triggers[0].Days) != 5 {
		t.Fatalf("triggers = %+v", schedule.Triggers)
	}
	if err := schedule.Validate(); err != nil {
		t.Fatalf("the host would refuse the schedule: %v", err)
	}
}

func TestARunAsksTheModelAppendsToOneNoteAndNotifiesWithAnAction(t *testing.T) {
	ctx := newContext()
	prompt := createPrompt(t, ctx)
	invoke(t, ctx, runAction, map[string]string{argID: prompt.ID})
	invoke(t, ctx, runAction, map[string]string{argID: prompt.ID})

	if len(ctx.ai.prompts) != 2 || ctx.ai.prompts[0] != "Summarize the weather" {
		t.Fatalf("model prompts = %q", ctx.ai.prompts)
	}
	if len(ctx.notes.notes) != 1 {
		t.Fatalf("a prompt keeps one note, got %d", len(ctx.notes.notes))
	}
	markdown := ctx.notes.notes["note-1"].Markdown
	if !strings.HasPrefix(markdown, "# Summarize the weather") || strings.Count(markdown, "Rain at noon.") != 2 {
		t.Fatalf("note = %q", markdown)
	}
	if len(ctx.system.sent) != 2 {
		t.Fatalf("notifications = %+v", ctx.system.sent)
	}
	sent := ctx.system.sent[0]
	if sent.Action == nil || sent.Action.Command != openCommandID || sent.Action.Arguments[argID] != prompt.ID || sent.Body != "Rain at noon." {
		t.Fatalf("notification = %+v", sent)
	}
	if err := sent.Action.Validate(); err != nil {
		t.Fatal(err)
	}
	stored, _, _ := promptByID(ctx, prompt.ID)
	if stored.NoteID != "note-1" || stored.LastError != "" || !stored.LastRunAt.Equal(testNow) {
		t.Fatalf("stored = %+v", stored)
	}
	if ctx.views.invalidations != 2 {
		t.Fatalf("an open page refreshed %d times after two runs, want 2", ctx.views.invalidations)
	}
}

func TestAFailedModelCallFailsTheRunAndIsRecordedWithoutANote(t *testing.T) {
	ctx := newContext()
	prompt := createPrompt(t, ctx)
	ctx.ai.err = errors.New("the model is down")
	if _, err := New().RunAction(ctx, api.Invocation{Ref: api.ActionRef{ID: runAction, Args: map[string]string{argID: prompt.ID}}}); err == nil {
		t.Fatal("a failed model call must fail the run so the host backs off")
	}
	stored, _, _ := promptByID(ctx, prompt.ID)
	if stored.LastError != "the model is down" || len(ctx.notes.notes) != 0 || len(ctx.system.sent) != 0 {
		t.Fatalf("stored = %+v, notes %d, notifications %d", stored, len(ctx.notes.notes), len(ctx.system.sent))
	}
}

func TestARunAppendsToTheNoteAsItWasSavedMeanwhile(t *testing.T) {
	ctx := newContext()
	prompt := createPrompt(t, ctx)
	invoke(t, ctx, runAction, map[string]string{argID: prompt.ID})
	note := ctx.notes.notes["note-1"]
	note.Markdown += "\nMy own line\n"
	note.UpdatedAt = note.UpdatedAt.Add(time.Hour)
	ctx.notes.notes["note-1"] = note
	invoke(t, ctx, runAction, map[string]string{argID: prompt.ID})
	if markdown := ctx.notes.notes["note-1"].Markdown; !strings.Contains(markdown, "My own line") || strings.Count(markdown, "Rain at noon.") != 2 {
		t.Fatalf("note = %q", markdown)
	}
}

func TestPausingAndDeletingKeepTheHostInStep(t *testing.T) {
	ctx := newContext()
	prompt := createPrompt(t, ctx)
	invoke(t, ctx, pauseActionID, map[string]string{argID: prompt.ID})
	if !ctx.schedules.held[prompt.ID].Paused {
		t.Fatal("pausing must tell the host")
	}
	invoke(t, ctx, resumeAction, map[string]string{argID: prompt.ID})
	if ctx.schedules.held[prompt.ID].Paused {
		t.Fatal("resuming must tell the host")
	}
	invoke(t, ctx, deleteAction, map[string]string{argID: prompt.ID})
	if len(ctx.schedules.held) != 0 {
		t.Fatalf("the host still holds %+v", ctx.schedules.held)
	}
	if prompts, _ := loadPrompts(ctx); len(prompts) != 0 {
		t.Fatalf("prompts = %+v", prompts)
	}
}

func TestOpenResultShowsTheNoteOfThePromptTheLaunchArgumentNames(t *testing.T) {
	ctx := newContext()
	prompt := createPrompt(t, ctx)
	invoke(t, ctx, runAction, map[string]string{argID: prompt.ID})
	result, err := New().RunAction(ctx, api.Invocation{Ref: api.ActionRef{ID: openCommandID}, Launch: api.LaunchContext{Arguments: map[string]string{argID: prompt.ID}}})
	if err != nil || result.View == nil || result.View.Kind != api.ViewPreview || !strings.Contains(result.View.Preview.Markdown, "Rain at noon.") {
		t.Fatalf("result = %+v, %v", result, err)
	}
}

func TestTheCreateRowAppearsForATypedPromptAndAnEmptyPromptIsRefused(t *testing.T) {
	ctx := newContext()
	rows, err := promptRows(ctx, "Summarize my day")
	if err != nil || len(rows) != 1 || rows[0].ID != "new" {
		t.Fatalf("rows = %+v, %v", rows, err)
	}
	_, err = New().RunAction(ctx, api.Invocation{Ref: api.ActionRef{ID: saveAction, Args: map[string]string{argText: "  ", argSpec: "daily 8:00"}}})
	if !errors.Is(err, api.ErrInvalidInput) {
		t.Fatalf("err = %v, want invalid input", err)
	}
}

func TestEveryActionRefValidates(t *testing.T) {
	ctx := newContext()
	prompt := createPrompt(t, ctx)
	view, err := listView(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := view.Validate(); err != nil {
		t.Fatalf("list view: %v", err)
	}
	picker := pickerView(prompt.ID, prompt.Text, "weekdays 7am")
	if err := picker.Validate(); err != nil {
		t.Fatalf("picker view: %v", err)
	}
	if len(picker.Items) < 2 || !strings.HasPrefix(picker.Items[0].Title, "Weekdays at 07:00") {
		t.Fatalf("picker rows = %+v", picker.Items)
	}
}
