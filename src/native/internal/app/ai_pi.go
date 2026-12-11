package app

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/egoist/mygo"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/ai/pi"
	"github.com/pablopunk/nvm/native/internal/platform/real"
)

// piHosts are the pi host engines of the open conversations, one per chat, so a chat keeps its context between replies.
var piHosts = struct {
	sync.Mutex
	engines map[string]*pi.Engine
	// spare holds the prepared host of the next conversation of each tier, which the first conversation to start takes.
	spare map[chat.Tier]*pi.Engine
}{engines: map[string]*pi.Engine{}, spare: map[chat.Tier]*pi.Engine{}}

// chatEngine is the engine that drives a conversation: the pi host, when this build ships it. Without it the replies run
// on the native loop, and so do those of a conversation that writes an extension: its instruction carries the guide,
// with the installed extensions and its own source, which change with every write, and the pi host starts a new
// session, without the chat's context, whenever the instruction changes. The native loop sends the whole transcript
// each turn, so the switch loses nothing.
func (p *App) chatEngine(c chat.Chat) agent.Engine {
	if c.Kind != chat.KindConversation {
		return nil
	}
	if c.WritesExtension() {
		closeConversationEngine(c.ID)
		return nil
	}
	if _, err := piRuntime(); err != nil {
		return nil
	}
	piHosts.Lock()
	defer piHosts.Unlock()
	engine, ok := piHosts.engines[c.ID]
	if !ok {
		engine = piHosts.spare[c.Tier]
		delete(piHosts.spare, c.Tier)
	}
	if engine == nil {
		engine = pi.New(p.piOptions(c))
	}
	piHosts.engines[c.ID] = engine
	return engine
}

// closeConversationEngine stops the pi host of a conversation that no longer uses it.
func closeConversationEngine(id string) {
	piHosts.Lock()
	engine := piHosts.engines[id]
	delete(piHosts.engines, id)
	piHosts.Unlock()
	if engine != nil {
		engine.Close()
	}
}

// spareConversationEngine is the engine the next conversation of tier will use, kept so it can be prepared before the
// conversation exists. It is nil when this build does not ship the pi host.
func (p *App) spareConversationEngine(tier chat.Tier) *pi.Engine {
	if _, err := piRuntime(); err != nil {
		return nil
	}
	piHosts.Lock()
	defer piHosts.Unlock()
	if engine, ok := piHosts.spare[tier]; ok {
		return engine
	}
	engine := pi.New(p.piOptions(chat.Chat{Kind: chat.KindConversation, Tier: tier}))
	piHosts.spare[tier] = engine
	return engine
}

// piOptions is what a conversation's pi host runs on: the app's tools and the extension tools, the account's access and
// the folders it keeps. The host only declares the tools; each call comes back to the turn's own toolset.
func (p *App) piOptions(c chat.Chat) pi.Options {
	tools := p.chatToolset().Registry.All()
	if p.builder != nil {
		tools = append(tools, p.builder.Tools()...)
	}
	return pi.Options{
		Worker:       real.NewWorker(),
		Runtime:      piRuntime,
		Access:       p.piAccess,
		Tools:        tools,
		System:       func() string { return p.systemPromptFor(c) },
		Role:         string(c.Tier),
		WorkspaceDir: filepath.Join(dataDir(), "pi", "workspace"),
		AgentDir:     filepath.Join(dataDir(), "pi", "agent"),
	}
}

// piAccess is the signed-in user's access to the backend, for the host's model calls.
func (p *App) piAccess() (pi.Access, error) {
	client := p.backendClient()
	if client == nil {
		return pi.Access{}, errors.New("sign in to Nevermind to use the assistant")
	}
	baseURL, token, headers, err := client.PiAccess()
	if err != nil {
		return pi.Access{}, err
	}
	return pi.Access{BaseURL: baseURL, Token: token, Headers: headers}, nil
}

// piRuntime finds the Node binary and the host script the package ships under its resources.
func piRuntime() (pi.Runtime, error) {
	dir, err := mygo.App.Path(mygo.PathResources)
	if err != nil {
		return pi.Runtime{}, errors.New("this build has no resources folder")
	}
	node := filepath.Join(dir, "pi", "bin", "node")
	if runtime.GOOS == "windows" {
		node += ".exe"
	}
	script := filepath.Join(dir, "pi", "host.mjs")
	for _, path := range []string{node, script} {
		if _, err := os.Stat(path); err != nil {
			return pi.Runtime{}, errors.New("this build does not ship the pi runtime")
		}
	}
	return pi.Runtime{Node: node, Script: script}, nil
}
