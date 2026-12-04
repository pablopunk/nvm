package chat

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/tools"
	"github.com/pablopunk/nvm/native/internal/features/toolservers"
	"github.com/pablopunk/nvm/native/internal/fixtures"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/platform/testpath"
)

// proposalRecordingManager records every proposal that reached the host; nothing else is expected to.
type proposalRecordingManager struct {
	mu        sync.Mutex
	proposals int
}

func (m *proposalRecordingManager) Overview(context.Context) ([]toolservers.ServerOverview, error) {
	return nil, nil
}

func (m *proposalRecordingManager) PreviewProposal(context.Context, toolservers.ProposedServer, bool) (string, toolservers.ImportPreview, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.proposals++
	return "", toolservers.ImportPreview{}, errors.New("held")
}

func (m *proposalRecordingManager) SaveShownImport(context.Context, string, string) (toolservers.ImportPreview, error) {
	return toolservers.ImportPreview{}, errors.New("not expected")
}

func (m *proposalRecordingManager) PrepareChange(context.Context, string, toolservers.ServerChangeKind) (toolservers.PreparedChange, error) {
	return toolservers.PreparedChange{}, errors.New("not expected")
}

func (m *proposalRecordingManager) ApplyChange(context.Context, toolservers.PreparedChange) error {
	return errors.New("not expected")
}

// TestAnExtensionStartedRegenerateCannotProposeAnMCPServer: Ask Again and Retry the user chose on the built-in chat page
// are the user's turns; the same Regenerate from any other path, such as an extension, is background work, so a
// proposal in it fails before the host holds a preview or asks.
func TestAnExtensionStartedRegenerateCannotProposeAnMCPServer(t *testing.T) {
	manager := &proposalRecordingManager{}
	set, err := tools.Standard(tools.Deps{
		Home: testpath.Abs("home", "u"), FS: fake.NewFS(), Shell: fake.NewShell(), Clipboard: fake.NewClipboard(),
		ToolServerManager: manager, Canonicalize: func(path string) (string, error) { return path, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	backend := fixtures.NewScriptedBackend(
		fixtures.TextReply("first"),
		fixtures.ToolCallReply("", fixtures.ToolCall{ID: "p1", Name: "add_mcp_server", Arguments: []string{`{"id":"echo","command":"echo-mcp"}`}}),
		fixtures.TextReply("done"),
	)
	f := newScriptedFixture(t, Toolset{Registry: set.Tools, Policy: set.Policy}, backend)
	chat := f.newChat()
	if err := f.svc.SendTypedByUser(chat.ID, "add my server", nil); err != nil {
		t.Fatal(err)
	}
	f.awaitTurn(chat.ID)
	if err := f.svc.Regenerate(chat.ID); err != nil {
		t.Fatal(err)
	}
	f.awaitTurn(chat.ID)
	manager.mu.Lock()
	defer manager.mu.Unlock()
	if manager.proposals != 0 {
		t.Fatal("a regenerate nobody chose reached the host with a proposal")
	}
	for _, message := range f.messages(chat.ID) {
		if message.Tool != nil && message.Tool.Name == "add_mcp_server" && message.Status != StatusFailed {
			t.Fatalf("the proposal ended %q, want failed", message.Status)
		}
	}
}
