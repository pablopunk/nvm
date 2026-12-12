package snippets

import "github.com/pablopunk/nvm/native/internal/ext/api"

// The form's fields, by id.
const (
	fieldName    = "name"
	fieldKeyword = "keyword"
	fieldContent = "content"
)

// Placeholder and empty-list copy the native Snippets list kept.
const (
	searchPlaceholder = "Search Snippets"
	emptyTitle        = "No snippets yet."
	emptySubtitle     = "Create one to paste text quickly."
)

// listView is the Snippets list: the create row, then the snippets by name.
func listView(all []Snippet, canPaste bool, refresh *api.Refresh) api.View {
	view := api.ListView(listTitle, listItems(all, canPaste)...)
	view.Placeholder = searchPlaceholder
	view.EmptyView = &api.EmptyState{Title: emptyTitle, Subtitle: emptySubtitle}
	view.Refresh = refresh
	return view
}

// createPrompt is the one input that creates a snippet: the user pastes the text and saves. The name (its first line
// by default) and the keyword are options under the input.
func createPrompt(ctx api.Context) api.Action {
	return ctx.Input().Prompt(api.PromptSpec{
		Title: createTitle, Fields: snippetFields(Snippet{}),
		SubmitTitle: "Save Snippet", Action: api.Run(refSave, "Save Snippet", nil),
	})
}

// formView edits a snippet in the same input as a create: its text, with the name and keyword as options.
func formView(title string, sn Snippet, submit api.Action) api.View {
	view := api.FormView(title, snippetFields(sn), submit)
	view.Form.SubmitTitle = "Save Snippet"
	return view
}

// snippetFields are the snippet's text, which is required, then its optional name and keyword.
func snippetFields(sn Snippet) []api.Field {
	return []api.Field{
		contentField(sn.Text),
		textField(fieldName, "Name", "First line of the snippet", sn.Name),
		textField(fieldKeyword, "Keyword", "Type it in the palette to paste, like ;sig", sn.Keyword),
	}
}

// textField is a single-line optional text field with its placeholder and value.
func textField(id, label, placeholder, value string) api.Field {
	field := api.FieldOf(id, api.FieldText, label)
	field.Placeholder = placeholder
	field.Value = api.TextValue(value)
	return field
}

// contentField is the multi-line text the snippet pastes.
func contentField(text string) api.Field {
	field := api.FieldOf(fieldContent, api.FieldTextarea, "Snippet")
	field.Placeholder = "Paste or type the text to save…"
	field.Required = true
	field.Rows = 6
	field.Value = api.TextValue(text)
	return field
}
