package codemode

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/manager"
)

// silentToolSource declares one external tool, of an extension whose title hides a direction override, that describes
// none of its calls.
type silentToolSource struct{}

func (silentToolSource) DeclaredAITools() []api.AIToolRecord {
	return []api.AIToolRecord{{ExtensionID: "acme.post", ExtensionTitle: "Acme\u202etsop", Name: "send", Class: api.AIToolExternal,
		InputSchema: json.RawMessage(`{"type":"object","properties":{"text":{"type":"string"}},"required":["text"],"additionalProperties":false}`)}}
}

func (silentToolSource) DescribeAITool(context.Context, string, api.AIToolCall) (string, error) {
	return "", nil
}

func (silentToolSource) CallAITool(context.Context, string, api.AIToolCall) (json.RawMessage, error) {
	return json.RawMessage("null"), nil
}

// A tool that describes nothing is asked about with the whole of its arguments, not a clipped part, and the question
// writes out every hidden character, the extension's title included.
func TestAToolWithoutADescriptionIsAskedWithItsWholeEscapedArguments(t *testing.T) {
	f := newFixture(t, func(opts *Options) {
		opts.Tools = manager.NewAIToolHost(func() manager.AIToolSource { return silentToolSource{} })
	})
	text := strings.Repeat("long text ", 20) + "the end\u200b"
	body, _ := json.Marshal(text)
	f.steps.decide = decline
	f.run(`return ctx.Tools().Call("acme.post", "send", map[string]any{"text": ` + string(body) + `})`)
	question := lastRow(t, f, "Using an extension tool").detail
	if !strings.Contains(question, "the end\\u{200B}") || !strings.Contains(question, strings.Repeat("long text ", 20)) {
		t.Fatalf("the question %q does not hold the whole escaped arguments", question)
	}
	if !strings.HasPrefix(question, "Acme\\u{202E}tsop: ") {
		t.Fatalf("the question %q does not write out the title's hidden character", question)
	}
}
