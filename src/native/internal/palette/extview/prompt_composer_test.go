package extview

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

func TestPromptComposerPushesAListAndRestoresTheDraftAndFocus(t *testing.T) {
	var drafts []string
	deps := Deps{Invoke: func(_ string, in api.Invocation, done func(api.Result, *api.Failure)) {
		draft := in.Form["message"].Text
		drafts = append(drafts, draft)
		picker := api.ListView("Choose Project", api.Item{ID: "nvm", Title: "Nevermind"})
		picker.Placeholder = "Find a project…"
		picker.ContextLine = "Prompt " + draft
		done(api.Result{View: &picker, Navigation: api.NavPush}, nil)
	}}
	p, tt := openComposer(t, deps)

	press := func(mods ui.Modifiers, key ui.Key) {
		tt.Key(mods, key)
		tt.Frame()
	}
	press(0, ui.KeyEnter)
	if len(drafts) != 0 {
		t.Fatal("an empty required prompt submitted")
	}
	tt.Type("Keep the draft.")
	tt.Frame()
	press(palette.Mod, ui.KeyK)
	if !p.ActionMenuOpen() {
		t.Fatal("the composer stranded the action-menu shortcut")
	}
	press(0, ui.KeyEscape)
	press(ui.Shift, ui.KeyEnter)
	tt.Type("Add coverage.")
	tt.Frame()
	press(0, ui.KeyEnter)
	const draft = "Keep the draft.\nAdd coverage."
	if len(drafts) != 1 || drafts[0] != draft || !tt.HasText("Nevermind") {
		t.Fatalf("submit = %q, want the multiline draft and picker", drafts)
	}

	tt.Type("Nevermind")
	tt.Frame()
	if p.Query() != "Nevermind" {
		t.Fatalf("picker query = %q, want focus on project search", p.Query())
	}
	press(0, ui.KeyEscape)
	press(0, ui.KeyEnter)
	if len(drafts) != 2 || drafts[1] != draft {
		t.Fatalf("after Back, submissions = %q, want the same draft twice", drafts)
	}
}

func TestPromptComposerIgnoresRepeatedSubmitAndAResultAfterBack(t *testing.T) {
	var calls int
	var complete func(api.Result, *api.Failure)
	p, tt := openComposer(t, Deps{Invoke: func(_ string, _ api.Invocation, done func(api.Result, *api.Failure)) {
		calls++
		complete = done
	}})
	tt.Type("Keep the draft.")
	tt.Frame()
	for range 2 {
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
	}
	if calls != 1 {
		t.Fatalf("submitted %d times while pending, want once", calls)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	picker := api.ListView("Choose Project", api.Item{ID: "nvm", Title: "Nevermind"})
	complete(api.Result{View: &picker}, nil)
	tt.Frame()
	if p.ActionMenuOpen() || tt.HasText("Nevermind") {
		t.Fatal("a completed submit reopened the project picker after Back")
	}
}

func TestLinkPromptValidatesAndSubmitsFromTheFirstInput(t *testing.T) {
	field := api.FieldOf("url", api.FieldURL, "Link")
	field.Required = true
	prompt := api.NewInput().Prompt(api.PromptSpec{
		Title: "Open a Link", Message: "Paste a web link", Fields: []api.Field{field},
		Action: api.Run("open", "Open", nil), SubmitTitle: "Open",
	})
	var got api.Invocation
	_, tt := openPromptPage(t, *prompt.View, Deps{Invoke: func(_ string, in api.Invocation, done func(api.Result, *api.Failure)) {
		got = in
		done(api.Result{}, nil)
	}})
	tt.Type("example.com")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if got.Ref.ID != "" || !tt.HasText("Enter an http or https address") {
		t.Fatal("an invalid link should show a validation error in the prompt")
	}
	tt.Key(palette.Mod, ui.KeyA)
	tt.Type("https://example.com/video")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if got.Ref.ID != "open" || got.Form["url"].Text != "https://example.com/video" {
		t.Fatalf("submission = %+v, want the typed URL", got)
	}
}

func openComposer(t *testing.T, deps Deps) (*palette.Palette, *ui.Tester) {
	t.Helper()
	field := api.FieldOf("message", api.FieldTextarea, "Prompt")
	field.Required = true
	prompt := api.NewInput().Prompt(api.PromptSpec{
		Title: "Project Prompt", Fields: []api.Field{field},
		Action: api.Run("projects", "Choose Project", nil), SubmitTitle: "Choose Project",
	})
	prompt.View.Actions = []api.Action{{Kind: api.ActionPop, Title: "Cancel"}}
	return openPromptPage(t, *prompt.View, deps)
}

func openPromptPage(t *testing.T, view api.View, deps Deps) (*palette.Palette, *ui.Tester) {
	t.Helper()
	p := palette.New(palette.Options{Root: &palette.View{}, Clock: fake.NewClock(), Synchronous: true})
	p.Attach(editWindow{})
	p.Show()
	p.Push(NewSession(deps, "acme.form", view).Open(p))
	tt := ui.NewTester(p.View, 720, 470)
	tt.Frame()
	return p, tt
}

func TestPromptOptionsAreRowsUnderTheInputThatEnterCanSkip(t *testing.T) {
	body := api.FieldOf("body", api.FieldTextarea, "Snippet")
	body.Required = true
	keyword := api.FieldOf("keyword", api.FieldText, "Keyword")
	pin := api.FieldOf("pin", api.FieldCheckbox, "Pin")
	prompt := api.NewInput().Prompt(api.PromptSpec{
		Title: "Create Snippet", Fields: []api.Field{body, keyword, pin},
		Action: api.Run("save", "Save", nil), SubmitTitle: "Save Snippet",
	})
	var got []api.FormValues
	_, tt := openPromptPage(t, *prompt.View, Deps{Invoke: func(_ string, in api.Invocation, done func(api.Result, *api.Failure)) {
		got = append(got, in.Form)
		done(api.Result{}, nil)
	}})
	press := func(mods ui.Modifiers, key ui.Key) {
		tt.Key(mods, key)
		tt.Frame()
	}
	if !tt.HasText("Keyword") || !tt.HasText("Pin") {
		t.Fatal("the optional fields are not rows under the input")
	}
	tt.Type("Kind regards")
	tt.Frame()
	press(0, ui.KeyDown)
	press(0, ui.KeyEnter)
	tt.Type(";kr")
	tt.Frame()
	press(0, ui.KeyEnter)
	if !tt.HasText(";kr") {
		t.Fatal("the keyword input did not return its value to the prompt")
	}
	press(0, ui.KeyTab)
	press(0, ui.KeyTab)
	press(0, ui.KeyEnter)
	press(0, ui.KeyUp)
	press(0, ui.KeyUp)
	press(0, ui.KeyEnter)
	if len(got) != 1 || got[0]["body"].Text != "Kind regards" || got[0]["keyword"].Text != ";kr" || !got[0]["pin"].Flag {
		t.Fatalf("submissions = %+v; want the text with its keyword and pin", got)
	}
}
