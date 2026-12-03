package toolservers

import (
	"context"
	"strings"
)

// redactedMark replaces a credential value found in server output.
const redactedMark = "[redacted]"

// minScrubbedLength skips values too short to scrub without mangling ordinary words.
const minScrubbedLength = 4

// scrubText removes every credential value a generation lends from text a server produced: errors, tool names,
// titles, descriptions and hints. A server may echo what it was given; its output must not carry it further.
func scrubText(text string, secrets []string) string {
	for _, secret := range secrets {
		if len(secret) >= minScrubbedLength {
			text = strings.ReplaceAll(text, secret, redactedMark)
		}
	}
	return text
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

// scrubTools returns the tool list with every server-written string scrubbed. The input schemas stay as listed: they
// are validated, not shown.
func scrubTools(tools []ToolDefinition, secrets []string) []ToolDefinition {
	scrubbed := make([]ToolDefinition, 0, len(tools))
	for _, tool := range tools {
		tool.Name = scrubText(tool.Name, secrets)
		tool.Title = scrubText(tool.Title, secrets)
		tool.Description = scrubText(tool.Description, secrets)
		if len(tool.Annotations) > 0 {
			tool.Annotations = []byte(scrubText(string(tool.Annotations), secrets))
		}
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
		return nil, scrubError(err, prepared.secrets)
	}
	return scrubTools(started.Tools, prepared.secrets), nil
}
