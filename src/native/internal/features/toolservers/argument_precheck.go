package toolservers

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// maxPreCheckedSchemaBytes bounds the schemas the pre-check runs on.
const maxPreCheckedSchemaBytes = 16 << 10

// preCheckRefusedKeywords put a schema outside the safe subset: references and identifiers, which make the walk a
// graph, and patternProperties, whose patterns are server-written regular expressions.
var preCheckRefusedKeywords = map[string]bool{
	"$ref": true, "$id": true, "$anchor": true, "$dynamicRef": true, "$dynamicAnchor": true, "$recursiveRef": true,
	"$recursiveAnchor": true, "patternProperties": true,
}

// combinatorKeywords may appear in the safe subset only where no other combinator encloses them.
var combinatorKeywords = map[string]bool{"allOf": true, "anyOf": true, "oneOf": true, "not": true, "if": true, "then": true, "else": true}

// preCheckable returns the decoded schema when it is inside the safe subset: small, with no reference, identifier or
// pattern property, and no combinator nested in another. Any other schema is not pre-checked.
func preCheckable(raw json.RawMessage) (map[string]any, bool) {
	if len(raw) == 0 || len(raw) > maxPreCheckedSchemaBytes {
		return nil, false
	}
	var schema map[string]any
	if json.Unmarshal(raw, &schema) != nil || schema == nil {
		return nil, false
	}
	return schema, insideSafeSubset(schema, false)
}

func insideSafeSubset(value any, inCombinator bool) bool {
	switch typed := value.(type) {
	case map[string]any:
		for key, child := range typed {
			if preCheckRefusedKeywords[key] || (combinatorKeywords[key] && inCombinator) {
				return false
			}
			if !insideSafeSubset(child, inCombinator || combinatorKeywords[key]) {
				return false
			}
		}
	case []any:
		for _, child := range typed {
			if !insideSafeSubset(child, inCombinator) {
				return false
			}
		}
	}
	return true
}

// maxMismatchRunes caps the text of a pre-check failure.
const maxMismatchRunes = 160

// describeMismatch names, in host words, the first place where instance does not match schema: the JSON path and the
// kind of failure, found in one walk that stops at the first failure. Property names from the schema are never
// copied; the path holds only keys the arguments themselves used. A mismatch the walk cannot place, such as one only a
// combinator or a bound sees, is reported at the root.
func describeMismatch(schema map[string]any, instance any, path string) string {
	problem, found := firstMismatch(schema, instance, path)
	if !found {
		problem = "the value at / is not allowed by the schema"
	}
	if runes := []rune(problem); len(runes) > maxMismatchRunes {
		problem = string(runes[:maxMismatchRunes]) + "…"
	}
	return problem
}

// firstMismatch walks schema and instance together through type, required, additionalProperties, properties and
// items, and returns the first failure it meets.
func firstMismatch(schema map[string]any, instance any, path string) (string, bool) {
	if kind, typed := expectedType(schema, instance); !typed {
		return fmt.Sprintf("expected %s at %s", kind, pathOrRoot(path)), true
	}
	switch value := instance.(type) {
	case map[string]any:
		return firstObjectMismatch(schema, value, path)
	case []any:
		items, ok := schema["items"].(map[string]any)
		if !ok {
			return "", false
		}
		for index, item := range value {
			if problem, found := firstMismatch(items, item, fmt.Sprintf("%s/%d", path, index)); found {
				return problem, true
			}
		}
	}
	return "", false
}

func firstObjectMismatch(schema map[string]any, object map[string]any, path string) (string, bool) {
	if required, ok := schema["required"].([]any); ok {
		for _, name := range required {
			if key, isText := name.(string); isText {
				if _, present := object[key]; !present {
					return "missing a required property at " + pathOrRoot(path), true
				}
			}
		}
	}
	properties, _ := schema["properties"].(map[string]any)
	for _, key := range sortedKeys(object) {
		property, declared := properties[key].(map[string]any)
		if !declared {
			if closed, ok := schema["additionalProperties"].(bool); ok && !closed {
				return "unexpected property at " + pathOrRoot(path+"/"+jsonPointerToken(key)), true
			}
			continue
		}
		if problem, found := firstMismatch(property, object[key], path+"/"+jsonPointerToken(key)); found {
			return problem, true
		}
	}
	return "", false
}

// sortedKeys makes the first failure the same on every run.
func sortedKeys(object map[string]any) []string {
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// expectedType reports whether instance has one of the types schema names, and those types for the message.
func expectedType(schema map[string]any, instance any) (string, bool) {
	var names []string
	switch typed := schema["type"].(type) {
	case string:
		names = []string{typed}
	case []any:
		for _, name := range typed {
			if text, ok := name.(string); ok {
				names = append(names, text)
			}
		}
	default:
		return "", true
	}
	for _, name := range names {
		if hasJSONType(instance, name) {
			return "", true
		}
	}
	return strings.Join(names, " or "), false
}

func hasJSONType(value any, name string) bool {
	switch name {
	case "object":
		_, ok := value.(map[string]any)
		return ok
	case "array":
		_, ok := value.([]any)
		return ok
	case "string":
		_, ok := value.(string)
		return ok
	case "boolean":
		_, ok := value.(bool)
		return ok
	case "null":
		return value == nil
	case "number":
		_, ok := value.(float64)
		return ok
	case "integer":
		number, ok := value.(float64)
		return ok && number == float64(int64(number))
	}
	return true
}

func jsonPointerToken(key string) string {
	return strings.ReplaceAll(strings.ReplaceAll(key, "~", "~0"), "/", "~1")
}

func pathOrRoot(path string) string {
	if path == "" {
		return "/"
	}
	return path
}
