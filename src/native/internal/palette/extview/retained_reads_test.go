package extview

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// slowExtension answers a session as an extension's child process does: each call waits until the test delivers its
// answer, between frames, as the host's UI thread does.
type slowExtension struct {
	t       *testing.T
	calls   map[string]func(api.Result, *api.Failure)
	load    func([]api.Item, *api.SnapshotEvidence, *api.Failure)
	created api.FormValues
}

func (x *slowExtension) deps() Deps {
	return Deps{
		Invoke: func(_ string, in api.Invocation, done func(api.Result, *api.Failure)) {
			if in.Ref.ID == "create" {
				x.created = in.Form
			}
			x.calls[in.Ref.ID] = done
		},
		Load: func(_, _ string, done func([]api.Item, *api.SnapshotEvidence, *api.Failure)) { x.load = done },
	}
}

// answer delivers the answer to the waiting call id.
func (x *slowExtension) answer(id string, result api.Result) {
	x.t.Helper()
	done := x.calls[id]
	if done == nil {
		x.t.Fatalf("the extension was not asked %q; calls %v", id, x.calls)
	}
	delete(x.calls, id)
	done(result, nil)
}

func notesList() api.View {
	view := api.View{Kind: api.ViewList, Title: "Notes", Placeholder: "Filter notes", IsLoading: true,
		Source: &api.DataSource{Loader: "notes"}, Refresh: &api.Refresh{Ref: &api.ActionRef{ID: "refresh"}}}
	return view
}

func notesItems(titles ...string) []api.Item {
	items := make([]api.Item, 0, len(titles))
	for _, title := range titles {
		items = append(items, api.Item{ID: title, Title: title, Primary: ptrAction(api.Run("new", "New Note", nil))})
	}
	return items
}

func newNoteForm() api.View {
	return api.View{Kind: api.ViewForm, Title: "New Note", Form: &api.FormSpec{
		Fields: []api.Field{api.FieldOf("name", api.FieldText, "Name")},
		Submit: &api.Action{Kind: api.ActionRun, Ref: &api.ActionRef{ID: "create"}},
	}}
}

// TestATypicalExtensionSessionReadsNoSignalOnce opens a list whose items an extension loads, filters it, opens a form
// from a row, types a field and submits it, and takes the extension's refreshed rows: the views read no signal outside
// a binding, write none while they are made, and leave no effect that never runs again.
func TestATypicalExtensionSessionReadsNoSignalOnce(t *testing.T) {
	x := &slowExtension{t: t, calls: map[string]func(api.Result, *api.Failure){}}
	p := palette.New(palette.Options{Root: &palette.View{Title: "Nevermind"}, Clock: fake.NewClock(), Synchronous: true})
	p.Attach(editWindow{})
	p.Show()
	p.Push(NewSession(x.deps(), "acme.notes", notesList()).Open(p))
	tt := ui.NewTester(p.View, 720, 470)
	tt.Frame()

	x.load(notesItems("Alpha", "Beta"), nil, nil)
	tt.Frame()
	if !tt.HasText("Alpha") || !tt.HasText("Beta") {
		t.Fatalf("the loaded rows did not show; texts = %v", tt.Texts())
	}
	tt.Type("alp")
	tt.Frame()
	if tt.HasText("Beta") {
		t.Fatalf("typing did not filter the rows; texts = %v", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	form := newNoteForm()
	x.answer("new", api.Result{View: &form, Navigation: api.NavPush})
	tt.Frame()
	if !tt.HasText("Name") {
		t.Fatalf("the form did not open; texts = %v", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Type("Ada")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Key(palette.Mod, ui.KeyEnter)
	tt.Frame()
	if x.created["name"].Text != "Ada" {
		t.Fatalf("the form submitted %+v, want the typed name", x.created)
	}
	x.answer("create", api.Result{Navigation: api.NavPop, DataChanged: true})
	tt.Frame()
	updated := listItems(notesItems("Ada", "Alpha", "Beta")...)
	x.answer("refresh", api.Result{View: &updated})
	tt.Frame()
	if !tt.HasText("Ada") {
		t.Fatalf("the extension's refreshed rows did not show; texts = %v", tt.Texts())
	}
	expectFollowed(t, tt)
}

// TestEditorAndPromptPagesReadNoSignalOnce types into an editor until its draft autosaves, and has a link prompt refuse
// a draft and take the corrected one: the pages that draw their own inputs follow what they read.
func TestEditorAndPromptPagesReadNoSignalOnce(t *testing.T) {
	r := openEditor(t, newMemDrafts(), draftOptions("v1"), "")
	editor := showEditor(t, r)
	editor.Type("A note")
	editor.Frame()
	if !editor.HasText("Unsaved changes") {
		t.Fatalf("the status line did not follow the typing; texts = %v", editor.Texts())
	}
	r.autosaveTick(defaultDraftDebounce)
	editor.Frame()
	if !editor.HasText("Draft saved") {
		t.Fatalf("the status line did not follow the autosave; texts = %v", editor.Texts())
	}
	expectFollowed(t, editor)

	field := api.FieldOf("url", api.FieldURL, "Link")
	field.Required = true
	prompt := api.NewInput().Prompt(api.PromptSpec{Title: "Open a Link", Fields: []api.Field{field}, Action: api.Run("open", "Open", nil)})
	_, tt := openPromptPage(t, *prompt.View, Deps{Invoke: func(string, api.Invocation, func(api.Result, *api.Failure)) {}})
	tt.Type("example.com")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !tt.HasText("Enter an http or https address") {
		t.Fatalf("the prompt did not name the problem; texts = %v", tt.Texts())
	}
	tt.Type("/x")
	tt.Frame()
	if tt.HasText("Enter an http or https address") {
		t.Fatalf("editing the draft kept the problem of the draft before it; texts = %v", tt.Texts())
	}
	expectFollowed(t, tt)
}

// expectFollowed fails when the view read a signal once outside a binding, wrote one while it was made, or made an
// effect that never runs again.
func expectFollowed(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside a binding: %v", u)
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Errorf("signals written while the view was made: %v", w)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("effects that read no signal: %v", e)
	}
}
