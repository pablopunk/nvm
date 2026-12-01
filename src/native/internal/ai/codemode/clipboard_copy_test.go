package codemode

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/builtins/clipboard"
	"github.com/pablopunk/nvm/native/internal/ext/manager"
)

// clipboardCopyTool is the clipboard built-in's tool that puts a history item back on the clipboard.
const clipboardCopyTool = "copy-clipboard-item"

// clipboardSource declares the clipboard built-in's real tools and records each copy that reached the clipboard.
type clipboardSource struct {
	mu          sync.Mutex
	copies      []string
	description string
	failure     error
}

func (s *clipboardSource) DeclaredAITools() []api.AIToolRecord {
	return toolRecordsOf(clipboard.New(nil).Manifest())
}

func (s *clipboardSource) DescribeAITool(context.Context, string, api.AIToolCall) (string, error) {
	if s.description != "" {
		return s.description, nil
	}
	return "Put the item “meeting notes” on the clipboard", nil
}

func (s *clipboardSource) CallAITool(_ context.Context, _ string, call api.AIToolCall) (json.RawMessage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failure != nil {
		return nil, s.failure
	}
	s.copies = append(s.copies, string(call.Args))
	return json.RawMessage("null"), nil
}

func (s *clipboardSource) written() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.copies)
}

func clipboardFixture(t *testing.T) (*fixture, *clipboardSource) {
	source := &clipboardSource{}
	host := manager.NewAIToolHost(func() manager.AIToolSource { return source })
	return newFixture(t, func(opts *Options) { opts.Tools = host }), source
}

const copyHistoryItem = `return ctx.Tools().Call("nevermind.clipboard", "copy-clipboard-item", map[string]any{"id": "a"})`

// A program's copy of a clipboard history item asks the user every time: a refusal writes nothing, and an allow writes
// once per answer.
func TestAProgramsClipboardCopyAsksBeforeItWrites(t *testing.T) {
	declared := false
	for _, record := range (&clipboardSource{}).DeclaredAITools() {
		declared = declared || (record.Name == clipboardCopyTool && record.Class == api.AIToolExternal)
	}
	if !declared {
		t.Fatalf("the clipboard built-in declares no external %s tool", clipboardCopyTool)
	}
	f, source := clipboardFixture(t)
	f.steps.decide = decline
	if result := f.run(copyHistoryItem); !result.Failed || source.written() != 0 {
		t.Fatalf("a refused copy wrote %d times: %+v", source.written(), result)
	}
	if row := lastRow(t, f, "Using an extension tool"); !row.asked {
		t.Fatalf("the copy did not ask: %+v", row)
	}
	f.steps.decide = allow
	if result := f.run(copyHistoryItem); result.Failed || source.written() != 1 {
		t.Fatalf("an allowed copy wrote %d times: %+v", source.written(), result)
	}
	if row := lastRow(t, f, "Using an extension tool"); !row.asked {
		t.Fatalf("the allowed copy did not ask first: %+v", row)
	}
}

// The question shows the extension's description whole, with its hidden characters written out and a spelled-out code
// point kept apart from the character it names.
func TestAToolCallsQuestionWritesOutHiddenCharacters(t *testing.T) {
	f, source := clipboardFixture(t)
	source.description = "Copy this text to the clipboard:\nsafe\u202Etxt.exe and a\\u{202E}b"
	f.steps.decide = decline
	f.run(copyHistoryItem)
	row := lastRow(t, f, "Using an extension tool")
	if want := `Copy this text to the clipboard:` + "\n" + `safe\u{202E}txt.exe and a\\u{202E}b`; !strings.HasSuffix(row.detail, want) {
		t.Fatalf("the question is %q; want it to end %q", row.detail, want)
	}
}
