package app

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/features/toolservers"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// slowLookupPrograms is LocalPrograms whose program lookup waits until released, as resolving a program on a slow disk
// does.
type slowLookupPrograms struct {
	*fake.LocalPrograms
	release chan struct{}
}

func (s slowLookupPrograms) Identify(ctx context.Context, command string, env map[string]string) (platform.ProgramIdentity, error) {
	<-s.release
	return s.LocalPrograms.Identify(ctx, command, env)
}

// leavingHost is the palette after the user pressed Escape on the editor: the action begun on the editor is no longer
// the page shown. It records any navigation a late completion attempts.
type leavingHost struct {
	recordingHost
	mu        sync.Mutex
	pops      int
	completed chan struct{}
}

func (h *leavingHost) Pop() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.pops++
}

func (h *leavingHost) BeginAction() func() bool {
	return func() bool {
		defer close(h.completed)
		return false
	}
}

// TestConfigEditorCompletionAfterEscapeDoesNotNavigate: the user submits the add editor and presses Escape while the
// program is still being resolved; the late completion neither pops the page now shown nor opens the preview.
func TestConfigEditorCompletionAfterEscapeDoesNotNavigate(t *testing.T) {
	files, programs := fake.NewFS(), fake.NewLocalPrograms()
	files.Seed(goldenMCPConfigPath, []byte(`{"mcpServers":{}}`))
	programs.Install("/usr/local/bin/echo-mcp", idleProgram)
	slow := slowLookupPrograms{LocalPrograms: programs, release: make(chan struct{})}
	host := toolservers.NewHost(toolservers.HostDeps{
		File: toolservers.OpenConfigFile(files, goldenMCPConfigPath), Programs: slow, HTTP: &fake.ToolServerHTTP{},
		Keychain: fake.NewKeychain(), Ledger: toolservers.NewMemoryLedger(), Clock: fake.NewClock(),
	})
	t.Cleanup(host.RetireAll)
	p := &App{}
	h := &leavingHost{completed: make(chan struct{})}
	add := api.ToolServerConfig("Add MCP Server", api.ToolServerConfigAdd, "", &api.ActionRef{ID: "preview-held"})
	p.previewToolServerConfig(h, host, "nevermind.mcp-servers", add, "echo-mcp --stdio")
	close(slow.release)
	select {
	case <-h.completed:
	case <-time.After(5 * time.Second):
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.pops != 0 || len(h.pushed) != 0 || len(h.toasts) != 0 {
		t.Fatalf("pops %d, pushed %v, toasts %v; want a late completion to change nothing", h.pops, h.pushed, h.toasts)
	}
}
