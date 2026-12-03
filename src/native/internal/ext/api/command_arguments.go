package api

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

// CommandArgument declares one input a command line run may pass, as `--arg name=value`.
//
// Scripts and Shortcuts.app run `nvm run <action-id> --arg name=value`. Declaring arguments is the opt-in: a command
// without declarations refuses every argument, and the palette, shortcuts and triggers never pass any.
//
// The extension's own process checks each run against these declarations right before the handler runs: undeclared
// names, missing required arguments and values of the wrong type are refused with CodeArgumentsRefused and nothing
// runs. Otherwise the extension says it accepted the arguments, which is what `nvm run` reports as started; that is
// the extension's word, not a check the host made. The handler reads the accepted values from LaunchContext.Arguments.
type CommandArgument struct {
	// Name is a letter, then letters, digits, - or _.
	//
	// It has at most MaxCommandArgumentNameBytes bytes, is case-sensitive and is unique within the command.
	Name string `json:"name"`
	// Type defaults to ArgumentString.
	Type CommandArgumentType `json:"type,omitempty"`
	// Required refuses a run that passes other arguments but not this one.
	//
	// A run with no arguments at all is the command's plain run, as from the palette, a shortcut or a trigger, so a
	// handler must still cope with an empty LaunchContext.Arguments. An optional argument that is left out is absent.
	Required bool `json:"required,omitempty"`
}

// CommandArgumentType is an argument's type. Every value reaches the handler as a string.
type CommandArgumentType string

const (
	// ArgumentString is any text without NUL, as given.
	ArgumentString CommandArgumentType = "string"
	// ArgumentNumber is a finite number, passed in shortest form ("2.50" is "2.5").
	ArgumentNumber CommandArgumentType = "number"
	// ArgumentBoolean is true/false, yes/no, on/off or 1/0, passed as "true" or "false".
	ArgumentBoolean CommandArgumentType = "boolean"
)

// The bounds of command arguments, for declarations and for each run.
const (
	MaxCommandArguments          = 16
	MaxCommandArgumentNameBytes  = 64
	MaxCommandArgumentValueBytes = 4096
)

// argumentsRefused is why a command refused its arguments. It is an ErrInvalidInput, so a handler that returns it
// fails as invalid input: only the host's check before the handler runs reports CodeArgumentsRefused.
type argumentsRefused struct{ reason string }

func (e argumentsRefused) Error() string { return "arguments refused: " + e.reason }

func (argumentsRefused) Is(target error) bool { return target == ErrInvalidInput }

func refuseArguments(format string, args ...any) error {
	return argumentsRefused{reason: fmt.Sprintf(format, args...)}
}

// validateArgumentDeclarations checks the names, types and count a command declares.
func validateArgumentDeclarations(declared []CommandArgument) error {
	if len(declared) > MaxCommandArguments {
		return fmt.Errorf("a command declares at most %d arguments", MaxCommandArguments)
	}
	seen := map[string]bool{}
	for _, argument := range declared {
		if !validArgumentName(argument.Name) {
			return fmt.Errorf("argument name %q must be a letter followed by letters, digits, - or _, at most %d bytes", argument.Name, MaxCommandArgumentNameBytes)
		}
		if seen[argument.Name] {
			return fmt.Errorf("argument %q is declared twice", argument.Name)
		}
		seen[argument.Name] = true
		if argument.Type != "" && !oneOf(argument.Type, ArgumentString, ArgumentNumber, ArgumentBoolean) {
			return fmt.Errorf("argument %q has unknown type %q", argument.Name, argument.Type)
		}
	}
	return nil
}

func validArgumentName(name string) bool {
	if name == "" || len(name) > MaxCommandArgumentNameBytes {
		return false
	}
	for i, r := range name {
		letter := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
		if !letter && (i == 0 || !(r >= '0' && r <= '9' || r == '-' || r == '_')) {
			return false
		}
	}
	return true
}

// AcceptArguments checks given against the command's declared arguments and returns the values the handler receives in
// canonical form. It refuses, as an ErrInvalidInput, any argument of a command that declares none, an undeclared
// name, a missing required argument, a value of the wrong type and more or larger arguments than the bounds allow. No
// arguments at all is the command's plain run and is accepted as nil, whatever it declares.
func (c Command) AcceptArguments(given map[string]string) (map[string]string, error) {
	if len(given) == 0 {
		return nil, nil
	}
	if len(c.Arguments) == 0 {
		return nil, refuseArguments("%s takes no arguments", c.Title)
	}
	if err := validateArgumentDeclarations(c.Arguments); err != nil {
		return nil, refuseArguments("%s declares its arguments wrongly: %v", c.Title, err)
	}
	if len(given) > MaxCommandArguments {
		return nil, refuseArguments("at most %d arguments", MaxCommandArguments)
	}
	declared := map[string]CommandArgument{}
	for _, argument := range c.Arguments {
		declared[argument.Name] = argument
	}
	accepted := make(map[string]string, len(given))
	for name, value := range given {
		argument, ok := declared[name]
		if !ok {
			return nil, refuseArguments("%s has no argument %q", c.Title, name)
		}
		canonical, err := canonicalArgumentValue(argument, value)
		if err != nil {
			return nil, refuseArguments("%v", err)
		}
		accepted[name] = canonical
	}
	if err := missingRequiredArgument(c.Arguments, given); err != nil {
		return nil, err
	}
	return accepted, nil
}

func missingRequiredArgument(declared []CommandArgument, given map[string]string) error {
	for _, argument := range declared {
		if _, ok := given[argument.Name]; argument.Required && !ok {
			return refuseArguments("the argument %q is required", argument.Name)
		}
	}
	return nil
}

func canonicalArgumentValue(argument CommandArgument, value string) (string, error) {
	if len(value) > MaxCommandArgumentValueBytes {
		return "", fmt.Errorf("the argument %q is longer than %d bytes", argument.Name, MaxCommandArgumentValueBytes)
	}
	if !utf8.ValidString(value) || strings.ContainsRune(value, 0) {
		return "", fmt.Errorf("the argument %q is not valid text", argument.Name)
	}
	switch argument.Type {
	case ArgumentNumber:
		number, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err != nil || math.IsInf(number, 0) || math.IsNaN(number) {
			return "", fmt.Errorf("the argument %q must be a number", argument.Name)
		}
		return strconv.FormatFloat(number, 'g', -1, 64), nil
	case ArgumentBoolean:
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "true", "yes", "on", "1":
			return "true", nil
		case "false", "no", "off", "0":
			return "false", nil
		}
		return "", fmt.Errorf("the argument %q must be true or false", argument.Name)
	}
	return value, nil
}

// WithAcceptedArguments returns in with its command line arguments accepted against the declarations of the command
// in.Ref names among commands. The process that runs the handler calls it with its own commands, so the declarations
// that decide are those of the code that runs. A run without arguments is returned as it is.
func (in Invocation) WithAcceptedArguments(commands []Command) (Invocation, error) {
	if len(in.Launch.Arguments) == 0 {
		return in, nil
	}
	for _, command := range commands {
		if command.ID != in.Ref.ID {
			continue
		}
		accepted, err := command.AcceptArguments(in.Launch.Arguments)
		if err != nil {
			return in, err
		}
		in.Launch.Arguments = accepted
		return in, nil
	}
	return in, refuseArguments("the extension has no command %q", in.Ref.ID)
}

// CheckArgumentBounds refuses arguments outside the bounds every command shares, whatever it declares: more than
// MaxCommandArguments, a name that no declaration could have and a value over MaxCommandArgumentValueBytes bytes or
// not valid text. The host applies it before it forwards arguments to the extension.
func (l LaunchContext) CheckArgumentBounds() error {
	given := l.Arguments
	if len(given) > MaxCommandArguments {
		return refuseArguments("at most %d arguments", MaxCommandArguments)
	}
	for name, value := range given {
		if !validArgumentName(name) {
			return refuseArguments("%q is not an argument name", name)
		}
		if _, err := canonicalArgumentValue(CommandArgument{Name: name}, value); err != nil {
			return refuseArguments("%v", err)
		}
	}
	return nil
}

// Argument is the value of a command argument this run received, and whether it was given.
func (l LaunchContext) Argument(name string) (string, bool) {
	value, ok := l.Arguments[name]
	return value, ok
}

// NumberArgument is the value of a declared number argument, and whether it was given.
func (l LaunchContext) NumberArgument(name string) (float64, bool) {
	value, ok := l.Arguments[name]
	if !ok {
		return 0, false
	}
	number, err := strconv.ParseFloat(value, 64)
	return number, err == nil
}

// BoolArgument is the value of a declared boolean argument; a missing argument is false.
func (l LaunchContext) BoolArgument(name string) bool {
	return l.Arguments[name] == "true"
}
