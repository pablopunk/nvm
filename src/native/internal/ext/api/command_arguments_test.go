package api

import (
	"errors"
	"maps"
	"strings"
	"testing"
)

func greetCommand() Command {
	return Command{ID: "greet", Title: "Greet", Arguments: []CommandArgument{
		{Name: "name", Required: true},
		{Name: "times", Type: ArgumentNumber},
		{Name: "loud", Type: ArgumentBoolean},
	}}
}

func TestCommandValidateChecksArgumentDeclarations(t *testing.T) {
	if err := greetCommand().Validate(); err != nil {
		t.Fatal(err)
	}
	tooMany := make([]CommandArgument, MaxCommandArguments+1)
	for i := range tooMany {
		tooMany[i] = CommandArgument{Name: "a" + strings.Repeat("x", i)}
	}
	for name, declared := range map[string][]CommandArgument{
		"empty name":    {{Name: ""}},
		"digit first":   {{Name: "1st"}},
		"space":         {{Name: "a b"}},
		"equals":        {{Name: "a=b"}},
		"long name":     {{Name: "a" + strings.Repeat("x", MaxCommandArgumentNameBytes)}},
		"duplicate":     {{Name: "a"}, {Name: "a"}},
		"unknown type":  {{Name: "a", Type: "date"}},
		"too many args": tooMany,
	} {
		if err := (Command{ID: "c", Title: "C", Arguments: declared}).Validate(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestAcceptArgumentsReturnsCanonicalValues(t *testing.T) {
	got, err := greetCommand().AcceptArguments(map[string]string{"name": " Ada ", "times": " 2.50 ", "loud": "Off"})
	want := map[string]string{"name": " Ada ", "times": "2.5", "loud": "false"}
	if err != nil || !maps.Equal(got, want) {
		t.Fatalf("got %v %v, want %v", got, err, want)
	}
}

func TestAcceptArgumentsTreatsNoArgumentsAsThePlainRun(t *testing.T) {
	for _, command := range []Command{greetCommand(), {ID: "plain", Title: "Plain"}} {
		if got, err := command.AcceptArguments(nil); got != nil || err != nil {
			t.Errorf("%s: %v %v", command.ID, got, err)
		}
	}
}

func TestAcceptArgumentsRefusesWhatTheCommandDoesNotDeclare(t *testing.T) {
	tooMany := map[string]string{}
	for i := range MaxCommandArguments + 1 {
		tooMany["a"+strings.Repeat("x", i)] = "1"
	}
	cases := []struct {
		command Command
		given   map[string]string
	}{
		{Command{ID: "plain", Title: "Plain"}, map[string]string{"name": "x"}},
		{greetCommand(), map[string]string{"name": "x", "other": "y"}},
		{greetCommand(), map[string]string{"times": "1"}},
		{greetCommand(), map[string]string{"name": "x", "times": "NaN"}},
		{greetCommand(), map[string]string{"name": "x", "times": "1e999"}},
		{greetCommand(), map[string]string{"name": "x", "loud": "sometimes"}},
		{greetCommand(), map[string]string{"name": "a\x00b"}},
		{greetCommand(), map[string]string{"name": "\xff"}},
		{greetCommand(), map[string]string{"name": strings.Repeat("x", MaxCommandArgumentValueBytes+1)}},
		{greetCommand(), tooMany},
	}
	for _, tc := range cases {
		if got, err := tc.command.AcceptArguments(tc.given); !errors.Is(err, ErrArgumentsRefused) || got != nil {
			t.Errorf("%s %.60v: %v %v", tc.command.ID, tc.given, got, err)
		}
	}
}

func TestLaunchContextArgumentReaders(t *testing.T) {
	launch := LaunchContext{Arguments: map[string]string{"name": "Ada", "times": "2.5", "loud": "true"}}
	if name, ok := launch.Argument("name"); !ok || name != "Ada" {
		t.Errorf("name %q %v", name, ok)
	}
	if times, ok := launch.NumberArgument("times"); !ok || times != 2.5 {
		t.Errorf("times %v %v", times, ok)
	}
	if !launch.BoolArgument("loud") || launch.BoolArgument("missing") {
		t.Error("boolean readers")
	}
	if _, ok := (LaunchContext{}).NumberArgument("times"); ok {
		t.Error("a missing number was reported as given")
	}
}
