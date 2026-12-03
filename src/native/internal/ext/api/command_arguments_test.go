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
		if got, err := tc.command.AcceptArguments(tc.given); !errors.Is(err, ErrInvalidInput) || got != nil {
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

func TestWithAcceptedArgumentsUsesTheNamedCommandsDeclarations(t *testing.T) {
	in := Invocation{Ref: ActionRef{ID: "greet"}, Launch: LaunchContext{Arguments: map[string]string{"name": "x", "times": "2.50"}}}
	got, err := in.WithAcceptedArguments([]Command{{ID: "other", Title: "Other"}, greetCommand()})
	if err != nil || got.Launch.Arguments["times"] != "2.5" || in.Launch.Arguments["times"] != "2.50" {
		t.Fatalf("got %v %v; the caller's map must stay as given", got.Launch.Arguments, err)
	}
	if _, err := in.WithAcceptedArguments([]Command{{ID: "other", Title: "Other"}}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("a command the extension does not list: %v", err)
	}
	plain := Invocation{Ref: ActionRef{ID: "missing"}}
	if got, err := plain.WithAcceptedArguments(nil); err != nil || got.Ref.ID != "missing" {
		t.Fatalf("a plain run: %v %v", got, err)
	}
}

// A handler that returns a refusal of its own fails as invalid input: the "nothing ran" code is the host's alone.
func TestAHandlerCannotReportArgumentsRefused(t *testing.T) {
	_, err := greetCommand().AcceptArguments(map[string]string{"other": "1"})
	if failure := FailureOf(err); failure.Code != CodeInvalid || !strings.Contains(failure.Message, `no argument "other"`) {
		t.Fatalf("failure %+v", failure)
	}
}

func TestCheckArgumentBoundsIgnoresDeclarations(t *testing.T) {
	if err := (LaunchContext{Arguments: map[string]string{"anything": "2.50", "flag": "maybe"}}).CheckArgumentBounds(); err != nil {
		t.Fatalf("schema-free bounds refused %v", err)
	}
	for _, given := range []map[string]string{
		{"a b": "1"}, {"": "1"}, {"1st": "1"}, {"a": strings.Repeat("x", MaxCommandArgumentValueBytes+1)}, {"a": "\xff"},
	} {
		if err := (LaunchContext{Arguments: given}).CheckArgumentBounds(); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%.40v accepted", given)
		}
	}
}

// A command whose declarations are invalid accepts nothing, rather than reading an unknown type as a string.
func TestAcceptArgumentsRefusesInvalidDeclarations(t *testing.T) {
	for name, declared := range map[string][]CommandArgument{
		"misspelled type": {{Name: "n", Type: "numbr"}},
		"duplicate name":  {{Name: "n"}, {Name: "n", Type: ArgumentNumber}},
	} {
		command := Command{ID: "c", Title: "C", Arguments: declared}
		if got, err := command.AcceptArguments(map[string]string{"n": "1"}); !errors.Is(err, ErrInvalidInput) || got != nil {
			t.Errorf("%s: %v %v", name, got, err)
		}
	}
}
