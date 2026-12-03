package actioncli

import (
	"encoding/json"
	"errors"
	"unicode/utf8"
)

// errUnknownRequestShape reports a request line that is not exactly what this version writes.
var errUnknownRequestShape = errors.New("the request is not one this version understands")

// requestKeys and argumentPairKeys are the only keys a request and an argument pair may have, matched exactly:
// encoding/json alone would also take "ARGS" for "args" and skip keys it does not know.
var (
	requestKeys      = map[string]bool{"v": true, "action": true, "args": true}
	argumentPairKeys = map[string]bool{"name": true, "value": true}
)

// decodeRequest reads one request line strictly: valid UTF-8 before any decoding, no key repeated in any object, and
// only the exact keys this version knows.
func decodeRequest(line []byte) (Request, error) {
	if !utf8.Valid(line) || refuseRepeatedKeys(line) != nil {
		return Request{}, errUnknownRequestShape
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(line, &fields) != nil || !onlyKnownKeys(fields, requestKeys) || fields["v"] == nil || fields["action"] == nil {
		return Request{}, errUnknownRequestShape
	}
	if !argumentsPresenceFitsVersion(fields) {
		return Request{}, errUnknownRequestShape
	}
	if raw, ok := fields["args"]; ok {
		var pairs []map[string]json.RawMessage
		if json.Unmarshal(raw, &pairs) != nil {
			return Request{}, errUnknownRequestShape
		}
		for _, pair := range pairs {
			if len(pair) != len(argumentPairKeys) || !onlyKnownKeys(pair, argumentPairKeys) {
				return Request{}, errUnknownRequestShape
			}
		}
	}
	var request Request
	if json.Unmarshal(line, &request) != nil || !request.understood() {
		return Request{}, errUnknownRequestShape
	}
	return request, nil
}

func onlyKnownKeys(fields map[string]json.RawMessage, known map[string]bool) bool {
	for key := range fields {
		if !known[key] {
			return false
		}
	}
	return true
}

// argumentsPresenceFitsVersion requires "args" to be absent from a plain request, null included, and to be a list in
// a request at the arguments version; the decoded request still has to carry at least one argument.
func argumentsPresenceFitsVersion(fields map[string]json.RawMessage) bool {
	var version int
	if json.Unmarshal(fields["v"], &version) != nil {
		return false
	}
	raw, present := fields["args"]
	if version != argumentsVersion {
		return !present
	}
	return present && len(raw) > 0 && raw[0] == '['
}
