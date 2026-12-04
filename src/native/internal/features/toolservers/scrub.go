package toolservers

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"sort"
	"strings"
)

// redactedMark replaces a credential value found in server output.
const redactedMark = "[redacted]"

// minScrubbedLength is the shortest form scrubbed: every non-empty bound secret is, accepting that a very short one
// also masks unrelated text that contains it.
const minScrubbedLength = 1

// scrubText removes every form of every credential a generation lends (see secretForms) from text a server produced:
// errors, tool names, titles, descriptions and hints. A server may echo what it was given; its output must not carry it
// further.
func scrubText(text string, secrets []string) string {
	for _, secret := range secrets {
		if len(secret) >= minScrubbedLength {
			text = strings.ReplaceAll(text, secret, redactedMark)
		}
	}
	return text
}

// secretForms are the spellings of one credential a server may echo: the value itself, the value of an
// "<scheme> <token>" header without its scheme, and each of those in standard and URL-safe base64 (padded or not) and
// URL-escaped. Longer forms come first, so a form is replaced before a shorter one inside it.
func secretForms(secrets []string) []string {
	seen := map[string]bool{}
	var forms []string
	add := func(form string) {
		if len(form) >= minScrubbedLength && !seen[form] {
			seen[form] = true
			forms = append(forms, form)
		}
	}
	for _, secret := range secrets {
		values := []string{secret}
		if scheme, token, ok := strings.Cut(strings.TrimSpace(secret), " "); ok && scheme != "" && strings.TrimSpace(token) != "" {
			values = append(values, strings.TrimSpace(token))
		}
		for _, value := range values {
			add(value)
			for _, encoding := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
				add(encoding.EncodeToString([]byte(value)))
			}
			add(url.QueryEscape(value))
			add(url.PathEscape(value))
		}
	}
	sort.SliceStable(forms, func(i, j int) bool { return len(forms[i]) > len(forms[j]) })
	return forms
}

// scrubbedError keeps the cause for errors.Is and reports a message scrubbed of credential values.
type scrubbedError struct {
	message string
	cause   error
}

func (e scrubbedError) Error() string { return e.message }
func (e scrubbedError) Unwrap() error { return e.cause }

func scrubError(err error, secrets []string) error {
	if err == nil {
		return nil
	}
	message := scrubText(err.Error(), secrets)
	if message == err.Error() {
		return err
	}
	return scrubbedError{message: message, cause: err}
}

// scrubTools returns the tool list with every server-written string scrubbed, input schemas included: these copies are
// what the user and the model see. Arguments are validated against the original schema the live generation listed.
func scrubTools(tools []ToolDefinition, secrets []string) []ToolDefinition {
	scrubbed := make([]ToolDefinition, 0, len(tools))
	for _, tool := range tools {
		tool.SourceFingerprint = tool.Fingerprint()
		tool.Name = scrubText(tool.Name, secrets)
		tool.Title = scrubText(tool.Title, secrets)
		tool.Description = scrubText(tool.Description, secrets)
		if len(tool.Annotations) > 0 {
			tool.Annotations = []byte(scrubText(string(tool.Annotations), secrets))
		}
		tool.InputSchema = scrubJSON(tool.InputSchema, secrets)
		scrubbed = append(scrubbed, tool)
	}
	return scrubbed
}

// ListTools starts the server when it is not running and returns its tools scrubbed of the credentials it was given,
// for showing to the user. Errors are scrubbed the same way.
func (h *Host) ListTools(ctx context.Context, serverID string) ([]ToolDefinition, error) {
	prepared, err := h.prepare(ctx, serverID)
	if err != nil {
		return nil, err
	}
	started, err := h.launch(ctx, prepared)
	if err != nil {
		return nil, scrubError(err, h.secretsOf(prepared))
	}
	return scrubTools(started.Tools, h.secretsOf(prepared)), nil
}

// scrubResult returns a tool's answer with every credential form removed from each string in its content and structured
// content, keys included. The JSON is decoded and encoded again, so a short credential never breaks its structure.
func scrubResult(result ToolResult, secrets []string) ToolResult {
	result.Content = scrubJSON(result.Content, secrets)
	result.StructuredContent = scrubJSON(result.StructuredContent, secrets)
	return result
}

// scrubJSON scrubs every string of a JSON document. A document that cannot be read is dropped, never passed on unscrubbed.
func scrubJSON(raw json.RawMessage, secrets []string) json.RawMessage {
	if len(raw) == 0 || len(secrets) == 0 {
		return raw
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil
	}
	encoded, err := json.Marshal(scrubValue(value, secrets))
	if err != nil {
		return nil
	}
	return encoded
}

func scrubValue(value any, secrets []string) any {
	switch typed := value.(type) {
	case string:
		return scrubText(typed, secrets)
	case []any:
		for i, item := range typed {
			typed[i] = scrubValue(item, secrets)
		}
		return typed
	case map[string]any:
		scrubbed := make(map[string]any, len(typed))
		for key, item := range typed {
			scrubbed[scrubText(key, secrets)] = scrubValue(item, secrets)
		}
		return scrubbed
	}
	return value
}

// scrubbedDefinition is one tool's definition as the user and the model may see it.
func scrubbedDefinition(tool ToolDefinition, secrets []string) ToolDefinition {
	return scrubTools([]ToolDefinition{tool}, secrets)[0]
}
