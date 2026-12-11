package main

import "github.com/pablopunk/nvm/native/internal/ext/api"

// Widgets is written against the card fields before the closed card types, so the source no longer loads and the strip
// asks for it to be updated.
func Widgets(ctx api.Context) ([]api.Widget, error) {
	return []api.Widget{{ID: "old", Title: "Inbox", Subtitle: "3 unread"}}, nil
}
