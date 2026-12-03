package main

import "github.com/pablopunk/nvm/native/internal/ext/api"

// Lists a command that declares arguments but has no RunAction, so no run can start.

func Commands(ctx api.Context) ([]api.Command, error) {
	return []api.Command{{ID: "greet", Title: "Greet", Arguments: []api.CommandArgument{{Name: "name"}}}}, nil
}
