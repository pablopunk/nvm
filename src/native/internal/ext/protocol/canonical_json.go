package protocol

import (
	"bytes"
	"encoding/json"
	"strings"
)

// decodeJSONKeepingNumbers decodes value with its numbers as written, so 1.0 and 10000000000000001 keep their digits.
func decodeJSONKeepingNumbers(value []byte) (any, bool) {
	trimmed := bytes.TrimSpace(value)
	if len(trimmed) == 0 {
		return map[string]any{}, true
	}
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	decoder.UseNumber()
	var decoded any
	if decoder.Decode(&decoded) != nil || decoder.More() {
		return nil, false
	}
	return decoded, true
}

// encodeJSONForPeople encodes value compactly with sorted keys and without escaping <, > and &.
func encodeJSONForPeople(value any) string {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if encoder.Encode(value) != nil {
		return ""
	}
	return strings.TrimSuffix(out.String(), "\n")
}
