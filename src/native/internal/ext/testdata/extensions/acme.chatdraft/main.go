package main

import "github.com/pablopunk/nvm/native/internal/ext/api"

// acme.chatdraft is the dev fixture of the chat composer's draft attachments: a chat view that starts with a picture
// chip and a text chip the user can remove before they type the question. The text chip is a file with a path the
// host would issue; here it is a plain path, since only the host resolves handles.

func Commands(ctx api.Context) ([]api.Command, error) {
	return []api.Command{{ID: "chat-draft", Title: "Dev UI · Chat Draft Attachments"}}, nil
}

func RunAction(ctx api.Context, in api.Invocation) (api.Result, error) {
	view := api.NewChatView("Chat draft fixture", api.ModelSmart, api.ActionRef{ID: "submit"})
	view.Chat.Attach = true
	view.Chat.AttachFiles = true
	view.Chat.Draft = ""
	view.Chat.DraftImages = []api.ChatImage{{Title: "Screenshot", DataURL: "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="}}
	view.Chat.DraftFiles = []api.ChatFile{{Title: "Selected text", Path: "/fixture/selection.txt"}}
	return api.Result{View: &view}, nil
}
