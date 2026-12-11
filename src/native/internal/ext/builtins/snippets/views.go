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

// createPrompt is the one input that creates a snippet: the user pastes the text and saves. The name comes from its
// first line, and Edit adds a keyword later.
func createPrompt(ctx api.Context) api.Action {
	field := api.FieldOf(fieldContent, api.FieldTextarea, "Snippet")
	field.Placeholder = "Paste or type the text to save…"
	field.Required = true
	return ctx.Input().Prompt(api.PromptSpec{
		Title: createTitle, Fields: []api.Field{field},
		SubmitTitle: "Save Snippet", Action: api.Run(refSave, "Save Snippet", nil),
	})
}

// formView is the form that edits a snippet. The content is required; the name defaults to its first line, and the
// keyword is optional and unique.
func formView(title string, sn Snippet, submit api.Action) api.View {
	fields := []api.Field{
		optionalField(fieldName, "Name", "First line of the snippet", sn.Name),
		optionalField(fieldKeyword, "Keyword", "Type it in the palette to paste, like ;sig", sn.Keyword),
		contentField(sn.Text),
	}
	return api.FormView(title, fields, submit)
}

// optionalField is a single-line field the form can save without.
func optionalField(id, label, placeholder, value string) api.Field {
	return textField(id, label, placeholder, value)
}

// textField is a single-line text field with its placeholder and value.
func textField(id, label, placeholder, value string) api.Field {
	field := api.FieldOf(id, api.FieldText, label)
	field.Placeholder = placeholder
	field.Value = api.TextValue(value)
	return field
}

// contentField is the multi-line text the snippet pastes.
func contentField(text string) api.Field {
	field := api.FieldOf(fieldContent, api.FieldTextarea, "Content")
	field.Placeholder = "Text to paste…"
	field.Required = true
	field.Value = api.TextValue(text)
	return field
}
