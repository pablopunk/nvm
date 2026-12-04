package toolservers

import (
	"encoding/json"
	"strings"
)

// Input schema bounds. A tool whose schema breaks one is listed as unavailable with the reason.
const (
	MaxInputSchemaBytes = 64 << 10
	MaxInputSchemaDepth = 32
)

// inputSchemaUnavailableReason returns why a tool's input schema cannot be used, or "" when it can.
func inputSchemaUnavailableReason(schema json.RawMessage) string {
	if len(schema) > MaxInputSchemaBytes {
		return "the input schema is larger than 64 KiB"
	}
	if len(schema) == 0 {
		return ""
	}
	var decoded any
	if err := json.Unmarshal(schema, &decoded); err != nil {
		return "the input schema is not valid JSON"
	}
	if schemaDepth(decoded) > MaxInputSchemaDepth {
		return "the input schema is nested deeper than 32 levels"
	}
	if hasNonLocalReference(decoded) {
		return "the input schema refers to another document"
	}
	if reason := localReferenceProblem(decoded); reason != "" {
		return reason
	}
	return ""
}

func schemaDepth(value any) int {
	deepest := 0
	switch typed := value.(type) {
	case map[string]any:
		for _, child := range typed {
			deepest = max(deepest, schemaDepth(child))
		}
	case []any:
		for _, child := range typed {
			deepest = max(deepest, schemaDepth(child))
		}
	default:
		return 0
	}
	return deepest + 1
}

func hasNonLocalReference(value any) bool {
	switch typed := value.(type) {
	case map[string]any:
		for key, child := range typed {
			if reference, ok := child.(string); ok && (key == "$ref" || key == "$dynamicRef") && !strings.HasPrefix(reference, "#") {
				return true
			}
			if hasNonLocalReference(child) {
				return true
			}
		}
	case []any:
		for _, child := range typed {
			if hasNonLocalReference(child) {
				return true
			}
		}
	}
	return false
}
