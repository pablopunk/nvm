package codemode

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/manager"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// extensionFailureCanary is text an extension wrote into its failure, which only the user may read.
const extensionFailureCanary = "canary-9b2e-extension-diagnostic"

// failingToolSource is the snippets extension whose call fails with the canary in its words.
type failingToolSource struct {
	fakeToolSource
	failCall bool
}

func (s *failingToolSource) DispatchAITool(ctx context.Context, plan protocol.ToolPlan) (json.RawMessage, error) {
	if s.failCall {
		_, _ = s.fakeToolSource.DispatchAITool(ctx, plan)
		return nil, fmt.Errorf("token %s leaked", extensionFailureCanary)
	}
	return s.fakeToolSource.DispatchAITool(ctx, plan)
}

// The words of an extension tool's failure reach the user's row and never the model: the model's journal and the program's error carry the host's reason and the error code only.
func TestAnExtensionToolsFailureTextNeverReachesTheModel(t *testing.T) {
	cases := map[string]struct {
		source *failingToolSource
		code   api.ErrorCode
	}{
		"call fails": {&failingToolSource{failCall: true}, api.CodeInternal},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			c.source.snippets = map[string]string{"snip-1": "Signature"}
			f := newFixture(t, func(opts *Options) {
				opts.Tools = manager.NewAIToolHost(func() manager.AIToolSource { return c.source })
			})
			f.steps.decide = allow
			result := f.run(`_, err := ctx.Tools().Call("nevermind.snippets", "delete-snippet", map[string]any{"id": "snip-1"})
	if err != nil {
		return nil, err
	}
	return "done", nil`)
			t.Logf("model reads: %s", result.Text)
			if strings.Contains(result.Text, extensionFailureCanary) {
				t.Fatalf("the model read the extension's failure text: %s", result.Text)
			}
			if !result.Failed || !strings.Contains(result.Text, "error code "+string(c.code)) {
				t.Fatalf("the model cannot tell the call failed with %s: %+v", c.code, result)
			}
			if row := lastRow(t, f, "Using an extension tool"); !strings.Contains(row.outcome, extensionFailureCanary) {
				t.Fatalf("the user's row %q does not show the extension's own message", row.outcome)
			}
		})
	}
}
