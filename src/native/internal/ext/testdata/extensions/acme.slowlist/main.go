package main

import (
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// Lists its commands slowly, so a run with arguments is admitted well before the extension accepts them.

func Commands(ctx api.Context) ([]api.Command, error) {
	time.Sleep(time.Second)
	return []api.Command{{ID: "greet", Title: "Greet", Arguments: []api.CommandArgument{{Name: "name"}}}}, nil
}

func RunAction(ctx api.Context, in api.Invocation) (api.Result, error) {
	return api.Result{}, nil
}
