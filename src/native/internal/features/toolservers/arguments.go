package toolservers

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/jsonschema-go/jsonschema"
)

// ErrInvalidArguments refuses a call whose arguments do not match the tool's input schema, before anyone is asked.
var ErrInvalidArguments = errors.New("the arguments do not match the tool's input schema")

// MaxArgumentDepth bounds how deeply arguments nest. Recursion through a schema's references ends with the instance,
// so this bound is also the bound of the validator's recursion.
const MaxArgumentDepth = 32

// validateArguments checks arguments against the tool's original input schema with the SDK's JSON Schema validator. A
// tool that listed no schema takes any arguments; one whose schema cannot be read or resolved cannot be called.
func validateArguments(tool ToolDefinition, arguments json.RawMessage) error {
	if len(tool.InputSchema) == 0 {
		return nil
	}
	if reason := inputSchemaUnavailableReason(tool.InputSchema); reason != "" {
		return fmt.Errorf("%w: %s", ErrToolUnavailable, reason)
	}
	var schema jsonschema.Schema
	if err := json.Unmarshal(tool.InputSchema, &schema); err != nil {
		return fmt.Errorf("%w: its input schema cannot be read", ErrToolUnavailable)
	}
	resolved, err := schema.Resolve(nil)
	if err != nil {
		return fmt.Errorf("%w: its input schema cannot be checked", ErrToolUnavailable)
	}
	var instance any = map[string]any{}
	if len(arguments) > 0 {
		if err := json.Unmarshal(arguments, &instance); err != nil {
			return fmt.Errorf("%w: they are not one JSON value", ErrInvalidArguments)
		}
	}
	if schemaDepth(instance) > MaxArgumentDepth {
		return fmt.Errorf("%w: they nest deeper than %d levels", ErrInvalidArguments, MaxArgumentDepth)
	}
	if err := resolved.Validate(instance); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidArguments, err)
	}
	return nil
}
