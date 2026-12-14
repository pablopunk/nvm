package main

import (
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/ai/builder"
	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/backend"
	"github.com/pablopunk/nvm/native/internal/ext/enablement"
	"github.com/pablopunk/nvm/native/internal/ext/manager"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/platform/real"
	"github.com/pablopunk/nvm/native/internal/store"
)

// builderTurnLimit bounds one builder turn: reading the guide, writing, fixing and installing the extension.
const builderTurnLimit = 10 * time.Minute

// builderHarness is one builder chat over the account and a real extension manager in its own folder: checks run in
// a child process of this binary, as in the app, and the extension installs and runs there. The conversation tools
// run over fake ports, as in the conversation eval.
type builderHarness struct {
	conversationHarness
	manager *manager.Manager
	root    string
	release *releaseFixture
}

func newBuilderHarness(client *backend.Client) (*builderHarness, error) {
	return newBuilderHarnessWithRelease(client, false)
}

func newBuilderHarnessWithRelease(client *backend.Client, withRelease bool) (*builderHarness, error) {
	dir, err := os.MkdirTemp("", "aieval-builder")
	if err != nil {
		return nil, err
	}
	ports := real.NewPorts()
	extPorts := extensionPortsOf(ports)
	var release *releaseFixture
	if withRelease {
		release, err = newReleaseFixture(filepath.Join(dir, "home"))
		if err != nil {
			_ = os.RemoveAll(dir)
			return nil, err
		}
		extPorts.Commands = release
		extPorts.Network = release
		extPorts.Worker = releaseWorker{Worker: extPorts.Worker, fixture: release}
	}
	state, err := store.Open(ports.FS, ports.Clock, filepath.Join(dir, "state"))
	if err != nil {
		return nil, err
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	root := filepath.Join(dir, "extensions")
	m, err := manager.New(extPorts, root, enablement.Open(state), manager.Options{
		Executable: exe,
		DataRoot:   filepath.Join(dir, "extension-data"),
		Home:       filepath.Join(dir, "home"),
	})
	if err != nil {
		return nil, err
	}
	files := fake.NewFS()
	if err := files.MkdirAll(harnessHome, 0o700); err != nil {
		return nil, err
	}
	chats, err := store.Open(files, ports.Clock, "/chats")
	if err != nil {
		return nil, err
	}
	set, err := fixtureTools(files)
	if err != nil {
		return nil, err
	}
	builderTools := map[string]bool{}
	h := &builderHarness{conversationHarness: conversationHarness{ui: newUIQueue(), dir: dir, tier: chat.TierSmart}, manager: m, root: root, release: release}
	var workshop *builder.Workshop
	h.svc = chat.New(chat.Options{
		Store:        chat.OpenStore(chats, ports.Clock),
		Clock:        ports.Clock,
		Client:       func() *backend.Client { return client },
		Connected:    func() bool { return true },
		Dispatch:     h.ui.dispatch,
		Tools:        chat.Toolset{Registry: set.Tools, Policy: builderPolicy{builder: builderTools, inner: fixtureOnlyPolicy{inner: set.Policy}}},
		BuilderTools: func(id string) chat.Toolset { return workshop.Toolset(id) },
		OnSettled: func(id string, outcome chat.Outcome) {
			workshop.Settled(id, outcome)
			h.outcome = outcome
		},
		SystemPrompt: func(c chat.Chat) string {
			if !c.WritesExtension() {
				return chat.ConversationSystemPrompt
			}
			return chat.ConversationSystemPrompt + "\n\n" + workshop.SystemPrompt(c)
		},
	})
	workshop = builder.New(h.svc, managerExtensions{m: m, fixtureCapabilitiesOnly: withRelease}, h.ui.dispatch)
	for _, tool := range workshop.Tools() {
		builderTools[tool.Name] = true
	}
	return h, nil
}

// builderPolicy lets the builder's own tools run, as the app does, and applies inner to every other call.
type builderPolicy struct {
	builder map[string]bool
	inner   agent.Policy
}

func (p builderPolicy) Decide(call backend.ToolCall, tool agent.Tool) agent.Decision {
	if p.builder[call.Function.Name] {
		return agent.Decision{Allow: true}
	}
	return p.inner.Decide(call, tool)
}

// Only the extension child, scoped storage, and a private clipboard are needed to probe generated code.
func extensionPortsOf(ports platform.Ports) manager.Ports {
	return manager.Ports{
		Files:     ports.FS,
		Clock:     ports.Clock,
		Worker:    real.NewWorker(),
		Processes: ports.Processes,
		Clipboard: fake.NewClipboard(),
		OS:        runtime.GOOS,
	}
}

// build starts a builder chat on tier, as the palette's new extension entry does, sends prompt, and returns the chat
// once the turn settled. Any question the turn asks is refused, as no request here needs one.
func (h *builderHarness) build(tier chat.Tier, prompt string) (chat.Chat, error) {
	record, err := h.svc.NewChat(chat.KindConversation, tier)
	if err != nil {
		return chat.Chat{}, err
	}
	if err := h.svc.StartBuilding(record.ID); err != nil {
		return chat.Chat{}, err
	}
	return h.askWithin(record.ID, prompt, builderTurnLimit)
}

func (h *builderHarness) close() {
	h.manager.Close()
	_ = os.RemoveAll(h.dir)
}
