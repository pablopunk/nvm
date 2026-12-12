package child

import (
	"encoding/json"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// runFixtureCommand runs one action of a fixture and returns the result the host would receive.
func runFixtureCommand(t *testing.T, fixture, command string) api.Result {
	t.Helper()
	_, responses := exchange(t, fixture, protocol.Request{ID: 1, Method: protocol.MethodRun, Invocation: &api.Invocation{Ref: api.ActionRef{ID: command}}})
	if len(responses) != 1 || responses[0].Failure != nil {
		t.Fatalf("%s/%s: responses = %+v; want one success", fixture, command, responses)
	}
	var result api.Result
	if err := json.Unmarshal(responses[0].Data, &result); err != nil {
		t.Fatalf("decode result: %v", err)
	}
	return result
}

func TestFormFixtureDeclaresEverySixteenFieldType(t *testing.T) {
	result := runFixtureCommand(t, "acme.form", "form")
	if result.View == nil || result.View.Kind != api.ViewForm || result.View.Form == nil {
		t.Fatalf("view = %+v; want a form", result.View)
	}
	seen := map[api.FieldType]bool{}
	for _, field := range result.View.Form.Fields {
		seen[field.Type] = true
	}
	for _, fieldType := range api.AllFieldTypes() {
		if !seen[fieldType] {
			t.Fatalf("the form fixture has no %s field", fieldType)
		}
	}
	if result.View.Form.Submit == nil || result.View.Form.Submit.Ref == nil || result.View.Form.Submit.Ref.ID != "save" {
		t.Fatalf("submit = %+v; want the save action", result.View.Form.Submit)
	}
	if err := result.View.Validate(); err != nil {
		t.Fatalf("the form view does not validate: %v", err)
	}
}

func TestPromptFixtureOpensItsNameWithPriorityAsAnOption(t *testing.T) {
	result := runFixtureCommand(t, "acme.form", "prompt")
	if result.View == nil || len(result.View.Items) != 1 {
		t.Fatalf("view = %+v; want one list item that opens the prompt", result.View)
	}
	primary := result.View.Items[0].Primary
	if primary == nil || primary.Kind != api.ActionPushView || primary.View == nil {
		t.Fatalf("primary = %+v; want a push-view action", primary)
	}
	layout, ok := primary.View.Form.PromptLayout()
	if primary.View.Kind != api.ViewForm || primary.View.Form.SubmitTitle != "Create" || !primary.View.Form.Composer || !ok ||
		layout.Main.ID != "name" || len(layout.Options) != 1 || layout.Options[0].ID != "priority" {
		t.Fatalf("prompt view = %+v; want the name input with priority as an option, submitting as Create", primary.View)
	}
	if got := primary.View.Form.Fields[0]; got.Type != api.FieldDescription || got.Description == "" {
		t.Fatalf("first prompt row = %+v; want the message", got)
	}
	if err := primary.Validate(); err != nil {
		t.Fatalf("the prompt action does not validate: %v", err)
	}
}

func TestProjectPromptFixtureCarriesTheDraftThroughTheChild(t *testing.T) {
	first := runFixtureCommand(t, "acme.form", "compose").View
	if first == nil || first.Form == nil || !first.Form.Composer {
		t.Fatalf("first step = %+v, want the native composer", first)
	}
	const draft = "Keep the draft.\nAdd coverage."
	_, responses := exchange(t, "acme.form", protocol.Request{ID: 1, Method: protocol.MethodRun, Invocation: &api.Invocation{
		Ref: *first.Form.Submit.Ref, Form: api.FormValues{"message": api.TextValue(draft)},
	}})
	if len(responses) != 1 || responses[0].Failure != nil {
		t.Fatalf("submit responses = %+v, want a project picker", responses)
	}
	var result api.Result
	if err := json.Unmarshal(responses[0].Data, &result); err != nil {
		t.Fatal(err)
	}
	if result.View == nil || result.View.Kind != api.ViewList || result.View.ContextLine == "" || result.Navigation != api.NavPush {
		t.Fatalf("submit result = %+v, want a pushed list with prompt context", result)
	}
	for _, row := range result.View.Items {
		if row.Primary == nil || row.Primary.Ref == nil || row.Primary.Ref.Args["message"] != draft {
			t.Fatalf("project %q did not carry the original multiline draft", row.ID)
		}
	}
}

func TestLinkPromptFixtureOpensDirectlyWithContext(t *testing.T) {
	view := runFixtureCommand(t, "acme.form", "url-prompt").View
	if view == nil || view.Form == nil || !view.Form.Composer {
		t.Fatalf("view = %+v, want the direct prompt", view)
	}
	fields := view.Form.Fields
	if len(fields) != 2 || fields[0].Type != api.FieldDescription || fields[1].Type != api.FieldURL {
		t.Fatalf("fields = %+v, want description and URL", fields)
	}
	if err := view.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestEditorFixtureOpensWithADraftAndAConflictHandler(t *testing.T) {
	result := runFixtureCommand(t, "acme.editor", "note")
	if result.View == nil || result.View.Kind != api.ViewEditor || result.View.Editor == nil {
		t.Fatalf("view = %+v; want an editor", result.View)
	}
	draft := result.View.Editor.Draft
	if draft == nil || draft.Key != "note-1" || draft.Version != "v1" || draft.OnConflict == nil || draft.OnConflict.ID != "resolve" {
		t.Fatalf("draft = %+v; want note-1 at v1 with a resolve handler", draft)
	}
}

func TestPickerFixtureDeclaresFileFilesAndFolderFields(t *testing.T) {
	result := runFixtureCommand(t, "acme.picker", "pick")
	if result.View == nil || result.View.Form == nil {
		t.Fatalf("view = %+v; want a form", result.View)
	}
	want := []api.FieldType{api.FieldFile, api.FieldFiles, api.FieldFolder}
	for i, field := range result.View.Form.Fields {
		if field.Type != want[i] {
			t.Fatalf("field %d = %s; want %s", i, field.Type, want[i])
		}
	}
}

func TestChatDraftFixtureStartsTheComposerWithAPictureAndATextChip(t *testing.T) {
	result := runFixtureCommand(t, "acme.chatdraft", "chat-draft")
	if result.View == nil || result.View.Kind != api.ViewChat || result.View.Chat == nil {
		t.Fatalf("view = %+v; want a chat", result.View)
	}
	chat := result.View.Chat
	if len(chat.DraftImages) != 1 || chat.DraftImages[0].Title != "Screenshot" || len(chat.DraftFiles) != 1 || chat.DraftFiles[0].Title != "Selected text" {
		t.Fatalf("draft = %+v, %+v; want a picture chip and a text chip", chat.DraftImages, chat.DraftFiles)
	}
	if err := result.View.Validate(); err != nil {
		t.Fatalf("the chat view does not validate: %v", err)
	}
}
