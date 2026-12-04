package toolservers

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

const (
	testConfigPath = "/home/acme/.config/nevermind/mcp.json"
	echoProgram    = "/usr/local/bin/echo-mcp"
)

// hostHarness is a Host over fake ports: an in-memory mcp.json, the echo server installed as a fake program, a fake
// keychain and a memory ledger. Time moves only when the test moves it.
type hostHarness struct {
	t        *testing.T
	files    *fake.FS
	programs *fake.LocalPrograms
	keychain *fake.Keychain
	ledger   *MemoryLedger
	file     *ConfigFile
	echo     *echoServer
	host     *Host
	clock    *fake.Clock
}

func newHostHarness(t *testing.T, config string) *hostHarness {
	t.Helper()
	h := &hostHarness{
		t: t, files: fake.NewFS(), programs: fake.NewLocalPrograms(), keychain: fake.NewKeychain(),
		ledger: NewMemoryLedger(), echo: newEchoServer(), clock: fake.NewClock(),
	}
	h.files.Seed(testConfigPath, []byte(config))
	h.programs.Install(echoProgram, h.echo.main)
	h.file = OpenConfigFile(h.files, testConfigPath)
	h.host = NewHost(HostDeps{
		File: h.file, Programs: h.programs, HTTP: &fake.ToolServerHTTP{}, Keychain: h.keychain, Ledger: h.ledger,
		Clock: h.clock,
	})
	t.Cleanup(h.host.RetireAll)
	return h
}

func (h *hostHarness) advance(d time.Duration) {
	h.clock.Jump(d)
}

// plan computes the current launch plan of a server.
func (h *hostHarness) plan(serverID string) LaunchPlan {
	h.t.Helper()
	config, err := h.file.Read()
	if err != nil {
		h.t.Fatal(err)
	}
	server, ok := config.Server(serverID)
	if !ok {
		h.t.Fatalf("no server %q", serverID)
	}
	plan, err := BuildLaunchPlan(context.Background(), h.programs, server)
	if err != nil {
		h.t.Fatal(err)
	}
	return plan
}

// token is the PlanToken the list shows for a server now.
func (h *hostHarness) token(serverID string) string {
	h.t.Helper()
	config, err := h.file.Read()
	if err != nil {
		h.t.Fatal(err)
	}
	server, _ := config.Server(serverID)
	return PlanToken(h.plan(serverID), server.Timeout)
}

// approve records the current plan of a server as approved in the palette, as Approve does.
func (h *hostHarness) approve(serverID string) LaunchPlan {
	h.t.Helper()
	plan := h.plan(serverID)
	h.host.approveLaunch(plan, ApprovedInPalette)
	return plan
}

// allowAll is an Asker that allows every call with the given scope.
type allowAll struct {
	scope     GrantScope
	mu        sync.Mutex
	questions []Question
}

func (a *allowAll) Ask(_ context.Context, question Question) (Answer, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.questions = append(a.questions, question)
	return Answer{Allowed: true, Scope: a.scope}, nil
}

func (a *allowAll) asked() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.questions)
}

const echoConfig = `{
  "mcpServers": {
    "echo": {
      "command": "echo-mcp",
      "args": ["--stdio"],
      "env": { "MODE": "test", "ECHO_TOKEN": "${secret:token}" },
      "x-editor": { "keep": true }
    }
  },
  "x-top-level": [1, 2, 3]
}
`
