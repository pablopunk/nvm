package agent

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// capUTF8 keeps at most limit bytes of text, cut on a rune boundary, and says how much was dropped.
func capUTF8(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return fmt.Sprintf("%s\n[output truncated: kept %d of %d bytes]", text[:cut], cut, len(text))
}

// normalizedArguments is the one form of a call's arguments that the turn validates, shows, keys answers by and runs
// (protocol.NormalizeArguments): an empty text is the empty object. Arguments it refuses come back as they are, and
// argumentsRefusal says why the call fails.
func normalizedArguments(arguments string) string {
	if strings.TrimSpace(arguments) == "" {
		return "{}"
	}
	normalized, err := protocol.NormalizeArguments([]byte(arguments))
	if err != nil {
		return arguments
	}
	return string(normalized)
}

// argumentsRefusal is why a call's arguments cannot run, such as a key given twice, or nil.
func argumentsRefusal(arguments string) error {
	if strings.TrimSpace(arguments) == "" {
		return nil
	}
	_, err := protocol.NormalizeArguments([]byte(arguments))
	return err
}

// isJSONObject reports whether text is one JSON object.
func isJSONObject(text string) bool {
	var object map[string]json.RawMessage
	return json.Unmarshal([]byte(text), &object) == nil && object != nil
}
