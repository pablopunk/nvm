package toolservers

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/google/jsonschema-go/jsonschema"
)

// ErrInvalidArguments refuses a call whose arguments cannot be sent as they are, or that the pre-check found do not
// match the tool's schema. The message is host text: a JSON path and the kind of mismatch, never validator output or
// schema values.
var ErrInvalidArguments = errors.New("the arguments do not match the tool's input schema")

// MaxArgumentDepth bounds how deeply arguments nest.
const MaxArgumentDepth = 32

// NormalizeArguments is the one payload a call validates, shows and sends: arguments parsed once, refused when an
// object repeats a key at any depth (readers disagree on which value wins), when they nest deeper than
// MaxArgumentDepth or are not one JSON object, and encoded again with sorted keys.
func NormalizeArguments(raw json.RawMessage) (json.RawMessage, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return json.RawMessage(`{}`), nil
	}
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	decoder.UseNumber()
	value, err := decodeWithoutDuplicateKeys(decoder, 0)
	if err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%w: they hold more than one JSON value", ErrInvalidArguments)
	}
	if _, isObject := value.(map[string]any); !isObject {
		return nil, fmt.Errorf("%w: they must be one JSON object", ErrInvalidArguments)
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("%w: they cannot be encoded", ErrInvalidArguments)
	}
	return encoded, nil
}

func decodeWithoutDuplicateKeys(decoder *json.Decoder, depth int) (any, error) {
	if depth > MaxArgumentDepth {
		return nil, fmt.Errorf("%w: they nest deeper than %d levels", ErrInvalidArguments, MaxArgumentDepth)
	}
	token, err := decoder.Token()
	if err != nil {
		return nil, fmt.Errorf("%w: they are not JSON", ErrInvalidArguments)
	}
	switch token {
	case json.Delim('{'):
		return decodeObjectWithoutDuplicateKeys(decoder, depth)
	case json.Delim('['):
		array := []any{}
		for decoder.More() {
			item, err := decodeWithoutDuplicateKeys(decoder, depth+1)
			if err != nil {
				return nil, err
			}
			array = append(array, item)
		}
		if _, err := decoder.Token(); err != nil {
			return nil, fmt.Errorf("%w: they are not JSON", ErrInvalidArguments)
		}
		return array, nil
	}
	return token, nil
}

func decodeObjectWithoutDuplicateKeys(decoder *json.Decoder, depth int) (any, error) {
	object := map[string]any{}
	for decoder.More() {
		keyToken, err := decoder.Token()
		key, isKey := keyToken.(string)
		if err != nil || !isKey {
			return nil, fmt.Errorf("%w: they are not JSON", ErrInvalidArguments)
		}
		if _, repeated := object[key]; repeated {
			return nil, fmt.Errorf("%w: an object repeats a key at depth %d", ErrInvalidArguments, depth+1)
		}
		value, err := decodeWithoutDuplicateKeys(decoder, depth+1)
		if err != nil {
			return nil, err
		}
		object[key] = value
	}
	if _, err := decoder.Token(); err != nil {
		return nil, fmt.Errorf("%w: they are not JSON", ErrInvalidArguments)
	}
	return object, nil
}

// preCheckArguments is a best-effort check for the user's sake, never a security boundary: the server validates every
// call itself. It runs only on schemas inside the safe subset (see preCheckable) and otherwise lets the call go on to
// approval. A mismatch is reported in host words only.
func preCheckArguments(tool ToolDefinition, normalized json.RawMessage) error {
	schema, ok := preCheckable(tool.InputSchema)
	if !ok {
		return nil
	}
	var parsed jsonschema.Schema
	if json.Unmarshal(tool.InputSchema, &parsed) != nil {
		return nil
	}
	resolved, err := parsed.Resolve(nil)
	if err != nil {
		return nil
	}
	var instance any
	if json.Unmarshal(normalized, &instance) != nil || resolved.Validate(instance) == nil {
		return nil
	}
	return fmt.Errorf("%w: %s", ErrInvalidArguments, describeMismatch(schema, instance, ""))
}
