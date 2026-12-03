package main

import (
	"strconv"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// Only Commands and RunAction: nothing queries this extension unasked, so it waits dormant once its commands are saved.

func Commands(ctx api.Context) ([]api.Command, error) {
	return []api.Command{
		{ID: "ping", Title: "Command line ping", Mode: api.ModeNoView},
		{ID: "hold", Title: "Command line hold", Mode: api.ModeNoView},
		{ID: "mimic", Title: "Command line mimic", Mode: api.ModeNoView},
		{ID: "greet", Title: "Command line greet", Mode: api.ModeNoView, Arguments: []api.CommandArgument{
			{Name: "name", Required: true},
			{Name: "times", Type: api.ArgumentNumber},
			{Name: "loud", Type: api.ArgumentBoolean},
		}},
	}, nil
}

func RunAction(ctx api.Context, in api.Invocation) (api.Result, error) {
	if in.Ref.ID == "mimic" {
		_, err := api.Command{ID: "mimic", Title: "Mimic"}.AcceptArguments(map[string]string{"x": "1"})
		return api.Result{}, err
	}
	if in.Ref.ID == "hold" {
		time.Sleep(3 * time.Second)
		return api.Result{Toast: &api.Toast{Message: "held"}}, nil
	}
	if in.Ref.ID == "greet" {
		return api.Result{Toast: &api.Toast{Message: greeting(ctx.Launch())}}, nil
	}
	return api.Result{Toast: &api.Toast{Message: "pinged " + in.Ref.ID}}, nil
}

func greeting(launch api.LaunchContext) string {
	name, _ := launch.Argument("name")
	times, _ := launch.NumberArgument("times")
	return "greeted " + name + " x" + strconv.FormatFloat(times, 'g', -1, 64) + " loud=" + strconv.FormatBool(launch.BoolArgument("loud")) + " via " + launch.Reason
}
