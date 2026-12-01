package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// NormalizeArguments is the one form of a call's JSON arguments that the host validates, shows, binds a grant to and
// runs: an object with sorted keys, no spacing and numbers as written. Empty or null arguments are the empty object. It
// refuses, wrapping api.ErrInvalidInput, arguments that are not one JSON object and ambiguous ones: an object, at any
// depth, with a key twice or two keys that differ only by case, which decoders resolve differently.
func NormalizeArguments(raw []byte) (json.RawMessage, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return json.RawMessage("{}"), nil
	}
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	decoder.UseNumber()
	value, err := decodeUnambiguousValue(decoder)
	if err != nil {
		return nil, fmt.Errorf("the arguments are not usable JSON: %v: %w", err, api.ErrInvalidInput)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("the arguments hold more than one JSON value: %w", api.ErrInvalidInput)
	}
	if _, isObject := value.(map[string]any); !isObject {
		return nil, fmt.Errorf("the arguments must be a JSON object: %w", api.ErrInvalidInput)
	}
	return json.RawMessage(encodeJSONForPeople(value)), nil
}

// decodeUnambiguousValue reads one JSON value token by token, refusing an object with a repeated key or two keys that
// differ only by case.
func decodeUnambiguousValue(decoder *json.Decoder) (any, error) {
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	switch delimiter := token.(type) {
	case json.Delim:
		if delimiter == '{' {
			return decodeUnambiguousObject(decoder)
		}
		if delimiter == '[' {
			return decodeUnambiguousArray(decoder)
		}
		return nil, fmt.Errorf("unexpected %q", delimiter)
	}
	return token, nil
}

func decodeUnambiguousObject(decoder *json.Decoder) (any, error) {
	object := map[string]any{}
	seen := map[string]string{}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		key, _ := token.(string)
		folded := strings.ToLower(strings.ToUpper(key))
		if earlier, repeated := seen[folded]; repeated {
			return nil, fmt.Errorf("the keys %q and %q name one field", earlier, key)
		}
		seen[folded] = key
		value, err := decodeUnambiguousValue(decoder)
		if err != nil {
			return nil, err
		}
		object[key] = value
	}
	_, err := decoder.Token()
	return object, err
}

func decodeUnambiguousArray(decoder *json.Decoder) (any, error) {
	array := []any{}
	for decoder.More() {
		value, err := decodeUnambiguousValue(decoder)
		if err != nil {
			return nil, err
		}
		array = append(array, value)
	}
	_, err := decoder.Token()
	return array, err
}
